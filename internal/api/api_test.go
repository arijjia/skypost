package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
)

type fakeRegistry struct {
	pb.PostRegistryClient
	posts map[string]*pb.Post
	err   error
}

func (f *fakeRegistry) ListPosts(context.Context, *pb.ListPostsRequest, ...grpc.CallOption) (*pb.ListPostsResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []*pb.Post
	for _, p := range f.posts {
		out = append(out, p)
	}
	return &pb.ListPostsResponse{Posts: out}, nil
}

func (f *fakeRegistry) GetPost(_ context.Context, in *pb.GetPostRequest, _ ...grpc.CallOption) (*pb.Post, error) {
	if p, ok := f.posts[in.Id]; ok {
		return p, nil
	}
	return nil, status.Error(codes.NotFound, "нет")
}

func (f *fakeRegistry) UpsertPost(_ context.Context, in *pb.UpsertPostRequest, _ ...grpc.CallOption) (*pb.Post, error) {
	if in.Post.Latitude > 90 {
		return nil, status.Error(codes.InvalidArgument, "широта")
	}
	f.posts[in.Post.Id] = in.Post
	return in.Post, nil
}

type fakeTracks struct {
	pb.TrackQueryClient
	err error
}

func (f *fakeTracks) ListActiveTracks(context.Context, *pb.ListActiveTracksRequest, ...grpc.CallOption) (*pb.ListActiveTracksResponse, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &pb.ListActiveTracksResponse{Tracks: []*pb.Track{{Id: "from-shards"}}}, nil
}

func (f *fakeTracks) GetTrack(_ context.Context, in *pb.GetTrackRequest, _ ...grpc.CallOption) (*pb.Track, error) {
	if in.Id == "t1" {
		return &pb.Track{Id: "t1", Points: []*pb.TrackPoint{{AltitudeM: 100}}}, nil
	}
	return nil, status.Error(codes.NotFound, "нет цели")
}

type fakeSnap struct {
	tracks []*pb.Track
	ok     bool
	err    error
}

func (f *fakeSnap) Load(context.Context) ([]*pb.Track, bool, error) { return f.tracks, f.ok, f.err }

func setup() (*Server, *fakeRegistry, *fakeTracks, *fakeSnap) {
	reg := &fakeRegistry{posts: map[string]*pb.Post{"p1": {Id: "p1", Latitude: 56.6}}}
	tr := &fakeTracks{}
	snap := &fakeSnap{tracks: []*pb.Track{{Id: "from-redis", TargetClass: pb.TargetClass_TARGET_CLASS_DRONE}}, ok: true}
	return &Server{Registry: reg, Tracks: tr, Snapshot: snap, Alerts: NewAlerts(3), Mesh: NewMesh(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}, reg, tr, snap
}

func do(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, rec.Body)
		}
	}
	return rec, out
}

func items(m map[string]any) []any { v, _ := m["items"].([]any); return v }

func TestPosts(t *testing.T) {
	s, reg, _, _ := setup()
	h := s.Handler()
	rec, body := do(t, h, "GET", "/posts", "")
	if rec.Code != 200 || len(items(body)) != 1 {
		t.Fatal(rec.Code, body)
	}
	if rec, body = do(t, h, "GET", "/posts/p1", ""); rec.Code != 200 || body["latitude"] != 56.6 {
		t.Fatal(rec.Code, body)
	}
	if rec, _ = do(t, h, "GET", "/posts/none", ""); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
	rec, body = do(t, h, "PUT", "/posts/p2", `{"name":"Пост 2","latitude":56.7,"longitude":12.9,"camera":{"hfovDeg":60}}`)
	if rec.Code != 200 || body["id"] != "p2" || reg.posts["p2"].Camera.HfovDeg != 60 {
		t.Fatal(rec.Code, body)
	}
	if rec, _ = do(t, h, "PUT", "/posts/p3", `{"latitude":100}`); rec.Code != 400 {
		t.Fatal(rec.Code)
	}
	if rec, _ = do(t, h, "PUT", "/posts/p3", `{"nope":1}`); rec.Code != 400 {
		t.Fatal(rec.Code)
	}
	reg.err = status.Error(codes.Unavailable, "registry down")
	if rec, _ = do(t, h, "GET", "/posts", ""); rec.Code != 503 {
		t.Fatal(rec.Code)
	}
	reg.err = errors.New("странное")
	if rec, _ = do(t, h, "GET", "/posts", ""); rec.Code != 502 {
		t.Fatal(rec.Code)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("обрыв") }

func TestPutBodyReadError(t *testing.T) {
	s, _, _, _ := setup()
	req := httptest.NewRequest("PUT", "/posts/x", errReader{})
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatal(rec.Code)
	}
}

func TestTracks(t *testing.T) {
	s, _, tr, snap := setup()
	h := s.Handler()
	rec, body := do(t, h, "GET", "/tracks", "")
	if rec.Header().Get("X-Source") != "redis" || items(body)[0].(map[string]any)["id"] != "from-redis" {
		t.Fatal(rec.Header(), body)
	}
	if items(body)[0].(map[string]any)["targetClass"] != "TARGET_CLASS_DRONE" {
		t.Fatal("перечисления — строками")
	}
	rec, body = do(t, h, "GET", "/tracks?source=shards", "")
	if rec.Header().Get("X-Source") != "shards" || items(body)[0].(map[string]any)["id"] != "from-shards" {
		t.Fatal(body)
	}
	// Снимка нет (или Redis упал) — идём в шарды.
	snap.ok, snap.err = false, errors.New("redis down")
	if rec, _ = do(t, h, "GET", "/tracks", ""); rec.Header().Get("X-Source") != "shards" {
		t.Fatal(rec.Header())
	}
	tr.err = status.Error(codes.Internal, "pg down")
	if rec, _ = do(t, h, "GET", "/tracks", ""); rec.Code != 502 {
		t.Fatal(rec.Code)
	}
	if rec, body = do(t, h, "GET", "/tracks/t1", ""); rec.Code != 200 || len(body["points"].([]any)) != 1 {
		t.Fatal(rec.Code, body)
	}
	if rec, _ = do(t, h, "GET", "/tracks/zz", ""); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
}

func encode(t *testing.T, m proto.Message) []byte {
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAlertsAndMeshFromKafka(t *testing.T) {
	s, _, _, _ := setup()
	h := s.Handler()
	ctx := context.Background()
	for _, id := range []string{"a1", "a2", "a3", "a4", "a2"} {
		if err := s.HandleAlert(ctx, bus.Message{Value: encode(t, &pb.Alert{Id: id, Message: id})}); err != nil {
			t.Fatal(err)
		}
	}
	_, body := do(t, h, "GET", "/alerts", "")
	got := items(body)
	if len(got) != 3 || got[0].(map[string]any)["id"] != "a2" || got[2].(map[string]any)["id"] != "a3" {
		t.Fatalf("тревоги: %v", got)
	}
	if err := s.HandleAlert(ctx, bus.Message{Value: []byte{0xff}}); err == nil {
		t.Fatal("мусор принят")
	}
	if err := s.HandleAlert(ctx, bus.Message{Value: encode(t, &pb.Alert{})}); err == nil {
		t.Fatal("тревога без id принята")
	}

	for _, st := range []*pb.NodeStatus{
		{PostId: "p2", TimeUnixMs: 10},
		{PostId: "p1", TimeUnixMs: 10, Neighbors: []*pb.Neighbor{{NodeId: "p2"}}},
		{PostId: "p1", TimeUnixMs: 5}, // устаревшее — не заменяет
	} {
		if err := s.HandleNodeStatus(ctx, bus.Message{Value: encode(t, st)}); err != nil {
			t.Fatal(err)
		}
	}
	_, body = do(t, h, "GET", "/mesh", "")
	nodes := items(body)
	if len(nodes) != 2 || nodes[0].(map[string]any)["postId"] != "p1" || len(nodes[0].(map[string]any)["neighbors"].([]any)) != 1 {
		t.Fatalf("mesh: %v", nodes)
	}
	if err := s.HandleNodeStatus(ctx, bus.Message{Value: []byte{0xff}}); err == nil {
		t.Fatal("мусор принят")
	}
	if err := s.HandleNodeStatus(ctx, bus.Message{Value: encode(t, &pb.NodeStatus{})}); err == nil {
		t.Fatal("состояние без id принято")
	}
}

func TestStaticPages(t *testing.T) {
	s, _, _, _ := setup()
	h := s.Handler()
	cases := []struct{ path, want string }{
		{"/", "skypost — админка"},
		{"/swagger/", "SwaggerUIBundle"},
		{"/openapi.yaml", "openapi: 3.0.3"},
		{"/healthz", "ok"},
	}
	for _, c := range cases {
		rec, _ := do(t, h, "GET", c.path, "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), c.want) {
			t.Fatalf("%s: %d", c.path, rec.Code)
		}
	}
	if rec, _ := do(t, h, "GET", "/swagger", ""); rec.Code != http.StatusMovedPermanently {
		t.Fatal(rec.Code)
	}
	if rec, _ := do(t, h, "GET", "/nothing", ""); rec.Code != 404 {
		t.Fatal(rec.Code)
	}
}

func TestWriteHelpersErrors(t *testing.T) {
	// Невалидный UTF-8 в строке ломает protojson — обработчик отвечает 500.
	bad := &pb.Alert{Id: "\xff"}
	rec := httptest.NewRecorder()
	writeList(rec, []*pb.Alert{bad})
	if rec.Code != 500 {
		t.Fatal(rec.Code)
	}
	rec = httptest.NewRecorder()
	writeMessage(rec, bad)
	if rec.Code != 500 {
		t.Fatal(rec.Code)
	}
}
