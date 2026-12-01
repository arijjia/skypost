// Package api — внешний REST API, Swagger UI и админка.
//
// Данные берутся из трёх источников:
//   - registry по gRPC — посты (чтение и изменение калибровки);
//   - fusion по gRPC — история цели; список активных целей — из снимка в
//     Redis, а если его нет — тоже из fusion;
//   - Kafka — тревоги (alerts) и состояния узлов (node-status) копятся в
//     памяти процесса.
package api

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
)

//go:embed web/*
var web embed.FS

// SnapshotLoader читает снимок активных целей.
type SnapshotLoader interface {
	Load(ctx context.Context) ([]*pb.Track, bool, error)
}

// Server — HTTP-обработчики.
type Server struct {
	Registry pb.PostRegistryClient
	Tracks   pb.TrackQueryClient
	Snapshot SnapshotLoader
	Alerts   *Alerts
	Mesh     *Mesh
	Log      *slog.Logger
}

// Handler — маршруты API.
func (s *Server) Handler() http.Handler {
	static, _ := fs.Sub(web, "web")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /posts", s.listPosts)
	mux.HandleFunc("GET /posts/{id}", s.getPost)
	mux.HandleFunc("PUT /posts/{id}", s.putPost)
	mux.HandleFunc("GET /tracks", s.listTracks)
	mux.HandleFunc("GET /tracks/{id}", s.getTrack)
	mux.HandleFunc("GET /alerts", s.listAlerts)
	mux.HandleFunc("GET /mesh", s.listMesh)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /swagger", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger/", http.StatusMovedPermanently)
	})
	mux.Handle("GET /swagger/", http.StripPrefix("/swagger/", serveFile(static, "swagger.html")))
	mux.Handle("GET /openapi.yaml", serveFile(static, "openapi.yaml"))
	mux.Handle("GET /{$}", serveFile(static, "admin.html"))
	return mux
}

func serveFile(dir fs.FS, name string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, dir, name)
	})
}

var marshal = protojson.MarshalOptions{EmitUnpopulated: true, UseEnumNumbers: false}

// writeList пишет {"items": [...]} с сообщениями proto в JSON.
func writeList[T proto.Message](w http.ResponseWriter, items []T) {
	raw := make([]json.RawMessage, 0, len(items))
	for _, it := range items {
		b, err := marshal.Marshal(it)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		raw = append(raw, b)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": raw})
}

func writeMessage(w http.ResponseWriter, m proto.Message) {
	b, err := marshal.Marshal(m)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, json.RawMessage(b))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// writeGRPCError переводит код gRPC в код HTTP.
func writeGRPCError(w http.ResponseWriter, err error) {
	st := status.Convert(err)
	code := http.StatusBadGateway
	switch st.Code() {
	case codes.NotFound:
		code = http.StatusNotFound
	case codes.InvalidArgument:
		code = http.StatusBadRequest
	case codes.Unavailable, codes.DeadlineExceeded:
		code = http.StatusServiceUnavailable
	}
	writeError(w, code, st.Message())
}

func timeout(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 5*time.Second)
}

func (s *Server) listPosts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	resp, err := s.Registry.ListPosts(ctx, &pb.ListPostsRequest{})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeList(w, resp.GetPosts())
}

func (s *Server) getPost(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	p, err := s.Registry.GetPost(ctx, &pb.GetPostRequest{Id: r.PathValue("id")})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeMessage(w, p)
}

func (s *Server) putPost(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var post pb.Post
	if err := protojson.Unmarshal(body, &post); err != nil {
		writeError(w, http.StatusBadRequest, "тело запроса: "+err.Error())
		return
	}
	post.Id = r.PathValue("id")
	ctx, cancel := timeout(r)
	defer cancel()
	saved, err := s.Registry.UpsertPost(ctx, &pb.UpsertPostRequest{Post: &post})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeMessage(w, saved)
}

// listTracks отдаёт снимок из Redis; без снимка спрашивает fusion.
// ?source=shards — всегда из шардов через fusion.
func (s *Server) listTracks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	if r.URL.Query().Get("source") != "shards" {
		tracks, ok, err := s.Snapshot.Load(ctx)
		if err != nil {
			s.Log.Warn("снимок целей", "err", err)
		}
		if ok {
			w.Header().Set("X-Source", "redis")
			writeList(w, tracks)
			return
		}
	}
	resp, err := s.Tracks.ListActiveTracks(ctx, &pb.ListActiveTracksRequest{})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	w.Header().Set("X-Source", "shards")
	writeList(w, resp.GetTracks())
}

func (s *Server) getTrack(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	t, err := s.Tracks.GetTrack(ctx, &pb.GetTrackRequest{Id: r.PathValue("id")})
	if err != nil {
		writeGRPCError(w, err)
		return
	}
	writeMessage(w, t)
}

func (s *Server) listAlerts(w http.ResponseWriter, _ *http.Request) { writeList(w, s.Alerts.List()) }

func (s *Server) listMesh(w http.ResponseWriter, _ *http.Request) { writeList(w, s.Mesh.List()) }

// HandleAlert — обработчик сообщений топика alerts.
func (s *Server) HandleAlert(_ context.Context, m bus.Message) error {
	var a pb.Alert
	if err := proto.Unmarshal(m.Value, &a); err != nil {
		return err
	}
	if a.GetId() == "" {
		return errors.New("тревога без id")
	}
	s.Alerts.Add(&a)
	return nil
}

// HandleNodeStatus — обработчик сообщений топика node-status.
func (s *Server) HandleNodeStatus(_ context.Context, m bus.Message) error {
	var st pb.NodeStatus
	if err := proto.Unmarshal(m.Value, &st); err != nil {
		return err
	}
	if st.GetPostId() == "" {
		return errors.New("состояние без id узла")
	}
	s.Mesh.Update(&st)
	return nil
}
