package fusion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/geo"
)

// ErrNotFound — цели нет.
var ErrNotFound = errors.New("цель не найдена")

// Store — постоянное хранилище наблюдений и целей (шарды PostgreSQL).
type Store interface {
	SaveObservation(ctx context.Context, o *pb.Observation) error
	SaveTrack(ctx context.Context, t *pb.Track, point *pb.TrackPoint) error
	ListActive(ctx context.Context) ([]*pb.Track, error)
	GetTrack(ctx context.Context, id string, limit int) (*pb.Track, error)
}

// Posts — откуда брать координаты постов.
type Posts interface {
	Post(ctx context.Context, id string) (*pb.Post, error)
}

// Snapshot — снимок активных целей для api (Redis).
type Snapshot interface {
	Save(ctx context.Context, tracks []*pb.Track) error
}

// Service — сервис сопровождения: Kafka observations → цели, тревоги.
type Service struct {
	pb.UnimplementedTrackQueryServer

	mu     sync.Mutex
	engine *Engine
	store  Store
	posts  Posts
	pub    bus.Publisher
	snap   Snapshot
	log    *slog.Logger
}

// NewService собирает сервис.
func NewService(engine *Engine, store Store, posts Posts, pub bus.Publisher, snap Snapshot, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	return &Service{engine: engine, store: store, posts: posts, pub: pub, snap: snap, log: log}
}

// HandleObservation обрабатывает сообщение из топика observations.
func (s *Service) HandleObservation(ctx context.Context, m bus.Message) error {
	var obs pb.Observation
	if err := proto.Unmarshal(m.Value, &obs); err != nil {
		return fmt.Errorf("разбор наблюдения: %w", err)
	}
	post, err := s.posts.Post(ctx, obs.GetPostId())
	if err != nil {
		return fmt.Errorf("пост %s: %w", obs.GetPostId(), err)
	}
	if err := s.store.SaveObservation(ctx, &obs); err != nil {
		s.log.Warn("запись наблюдения", "post", obs.GetPostId(), "err", err)
	}
	origin := s.engine.Frame().ToENU(geo.LatLon{Lat: post.GetLatitude(), Lon: post.GetLongitude(), Alt: post.GetAltitudeM()})

	s.mu.Lock()
	upd := s.engine.Observe(&obs, origin)
	var point *pb.TrackPoint
	if upd.Point != nil {
		point = s.engine.TrackPoint(*upd.Point)
	}
	s.mu.Unlock()

	if upd.Track != nil && upd.Track.GetLast() != nil {
		if err := s.store.SaveTrack(ctx, upd.Track, point); err != nil {
			s.log.Warn("запись цели", "track", upd.Track.GetId(), "err", err)
		}
	}
	s.publish(ctx, upd.Alerts)
	return nil
}

// Tick отмечает потерянные цели и обновляет снимок; вызывается по таймеру.
func (s *Service) Tick(ctx context.Context, now time.Time) {
	s.mu.Lock()
	lost, alerts := s.engine.Tick(now)
	active := s.engine.Active()
	s.mu.Unlock()
	for _, t := range lost {
		if err := s.store.SaveTrack(ctx, t, nil); err != nil {
			s.log.Warn("запись потерянной цели", "track", t.GetId(), "err", err)
		}
	}
	s.publish(ctx, alerts)
	if err := s.snap.Save(ctx, active); err != nil {
		s.log.Warn("снимок целей", "err", err)
	}
}

// Run вызывает Tick каждые every, пока не отменён ctx.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.Tick(ctx, now)
		}
	}
}

func (s *Service) publish(ctx context.Context, alerts []*pb.Alert) {
	for _, a := range alerts {
		s.log.Info("тревога", "kind", a.GetKind().String(), "track", a.GetTrackId(), "zone", a.GetZone())
		data, err := proto.Marshal(a)
		if err == nil {
			err = s.pub.Publish(ctx, bus.TopicAlerts, a.GetTrackId(), data)
		}
		if err != nil {
			s.log.Warn("публикация тревоги", "alert", a.GetId(), "err", err)
		}
	}
}

// ListActiveTracks — активные цели со всех шардов.
func (s *Service) ListActiveTracks(ctx context.Context, _ *pb.ListActiveTracksRequest) (*pb.ListActiveTracksResponse, error) {
	tracks, err := s.store.ListActive(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "список целей: %v", err)
	}
	return &pb.ListActiveTracksResponse{Tracks: tracks}, nil
}

// GetTrack — цель с историей из её шарда.
func (s *Service) GetTrack(ctx context.Context, req *pb.GetTrackRequest) (*pb.Track, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "не указан id цели")
	}
	t, err := s.store.GetTrack(ctx, req.GetId(), 2000)
	if errors.Is(err, ErrNotFound) {
		return nil, status.Errorf(codes.NotFound, "цель %q не найдена", req.GetId())
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "чтение цели: %v", err)
	}
	return t, nil
}

// ParseZones разбирает зоны вида «имя:широта:долгота:радиус_м;…».
func ParseZones(spec string, frame geo.Frame) ([]Zone, error) {
	var zones []Zone
	for _, item := range strings.Split(spec, ";") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.Split(item, ":")
		if len(parts) != 4 {
			return nil, fmt.Errorf("зона %q: ждали имя:широта:долгота:радиус", item)
		}
		var nums [3]float64
		for i, p := range parts[1:] {
			v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil {
				return nil, fmt.Errorf("зона %q: %w", item, err)
			}
			nums[i] = v
		}
		center := frame.ToENU(geo.LatLon{Lat: nums[0], Lon: nums[1], Alt: frame.Origin.Alt})
		zones = append(zones, Zone{Name: strings.TrimSpace(parts[0]), Center: center, Radius: nums[2]})
	}
	return zones, nil
}

// ParseLatLon разбирает «широта,долгота[,высота]».
func ParseLatLon(spec string) (geo.LatLon, error) {
	parts := strings.Split(spec, ",")
	if len(parts) < 2 || len(parts) > 3 {
		return geo.LatLon{}, fmt.Errorf("координаты %q: ждали широта,долгота[,высота]", spec)
	}
	var v [3]float64
	for i, p := range parts {
		f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return geo.LatLon{}, fmt.Errorf("координаты %q: %w", spec, err)
		}
		v[i] = f
	}
	return geo.LatLon{Lat: v[0], Lon: v[1], Alt: v[2]}, nil
}
