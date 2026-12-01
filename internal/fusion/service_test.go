package fusion

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/geo"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

type memStore struct {
	obs    []*pb.Observation
	tracks map[string]*pb.Track
	points map[string][]*pb.TrackPoint
	err    error
}

func newMemStore() *memStore {
	return &memStore{tracks: map[string]*pb.Track{}, points: map[string][]*pb.TrackPoint{}}
}

func (m *memStore) SaveObservation(_ context.Context, o *pb.Observation) error {
	m.obs = append(m.obs, o)
	return m.err
}

func (m *memStore) SaveTrack(_ context.Context, t *pb.Track, p *pb.TrackPoint) error {
	if m.err != nil {
		return m.err
	}
	m.tracks[t.Id] = t
	if p != nil {
		m.points[t.Id] = append(m.points[t.Id], p)
	}
	return nil
}

func (m *memStore) ListActive(context.Context) ([]*pb.Track, error) {
	if m.err != nil {
		return nil, m.err
	}
	var out []*pb.Track
	for _, t := range m.tracks {
		if t.State != pb.TrackState_TRACK_STATE_LOST {
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *memStore) GetTrack(_ context.Context, id string, _ int) (*pb.Track, error) {
	if m.err != nil {
		return nil, m.err
	}
	t, ok := m.tracks[id]
	if !ok {
		return nil, ErrNotFound
	}
	out := proto.Clone(t).(*pb.Track)
	out.Points = m.points[id]
	return out, nil
}

type mapPosts map[string]*pb.Post

func (m mapPosts) Post(_ context.Context, id string) (*pb.Post, error) {
	if p, ok := m[id]; ok {
		return p, nil
	}
	return nil, errors.New("нет поста")
}

type memSnap struct {
	tracks []*pb.Track
	err    error
}

func (s *memSnap) Save(_ context.Context, t []*pb.Track) error { s.tracks = t; return s.err }

func postsFromFrame() mapPosts {
	out := mapPosts{}
	for id, v := range posts {
		ll := frame.ToLatLon(v)
		out[id] = &pb.Post{Id: id, Latitude: ll.Lat, Longitude: ll.Lon, AltitudeM: ll.Alt}
	}
	return out
}

func msg(t *testing.T, o *pb.Observation) bus.Message {
	data, err := proto.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	return bus.Message{Topic: bus.TopicObservations, Key: o.PostId, Value: data}
}

func TestServiceEndToEnd(t *testing.T) {
	store, kafka, snap := newMemStore(), bus.NewMemory(), &memSnap{}
	zones, err := ParseZones("склад:"+fmtLL(geo.Vec3{E: 260, N: 515})+":20", frame)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(NewEngine(DefaultParams(), frame, zones, "trk"), store, postsFromFrame(), kafka, snap, quiet)
	ctx := context.Background()
	start, v := geo.Vec3{E: 200, N: 500, U: 120}, geo.Vec3{E: 15, N: 3}
	for i := range 50 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		for _, post := range []string{"p1", "p2", "p3"} {
			if err := s.HandleObservation(ctx, msg(t, sees(post, 1, flight(start, v, at), at, pb.TargetClass_TARGET_CLASS_DRONE))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(store.obs) != 150 {
		t.Fatalf("наблюдений сохранено %d", len(store.obs))
	}
	if len(store.tracks) != 1 || len(store.points["trk-1"]) != 149 {
		t.Fatalf("целей %d, точек %d", len(store.tracks), len(store.points["trk-1"]))
	}
	alerts := kafka.Messages(bus.TopicAlerts)
	if len(alerts) != 2 || alerts[0].Key != "trk-1" {
		t.Fatalf("тревоги %v", alerts)
	}
	s.Tick(ctx, t0.Add(5*time.Second))
	if len(snap.tracks) != 1 {
		t.Fatal("снимок не записан")
	}

	resp, err := s.ListActiveTracks(ctx, &pb.ListActiveTracksRequest{})
	if err != nil || len(resp.Tracks) != 1 {
		t.Fatal(resp, err)
	}
	tr, err := s.GetTrack(ctx, &pb.GetTrackRequest{Id: "trk-1"})
	if err != nil || len(tr.Points) != 149 {
		t.Fatal(err)
	}

	// Потеря: тревога и запись состояния lost.
	s.Tick(ctx, t0.Add(time.Minute))
	if store.tracks["trk-1"].State != pb.TrackState_TRACK_STATE_LOST {
		t.Fatal("состояние lost не записано")
	}
	if got := kafka.Messages(bus.TopicAlerts); len(got) != 3 {
		t.Fatalf("тревог %d", len(got))
	}
	if len(snap.tracks) != 0 {
		t.Fatal("потерянная цель в снимке")
	}
}

func fmtLL(v geo.Vec3) string {
	ll := frame.ToLatLon(v)
	return strings.Join([]string{ftoa(ll.Lat), ftoa(ll.Lon)}, ":")
}

func ftoa(f float64) string { return strconvFormat(f) }

func TestServiceErrors(t *testing.T) {
	store, kafka, snap := newMemStore(), bus.NewMemory(), &memSnap{}
	s := NewService(NewEngine(DefaultParams(), frame, nil, "e"), store, postsFromFrame(), kafka, snap, nil)
	s.log = quiet
	ctx := context.Background()
	if err := s.HandleObservation(ctx, bus.Message{Value: []byte{0xff}}); err == nil {
		t.Fatal("ждали ошибку разбора")
	}
	if err := s.HandleObservation(ctx, msg(t, &pb.Observation{PostId: "нет"})); err == nil {
		t.Fatal("ждали ошибку неизвестного поста")
	}
	// Сбои хранилища, Kafka и Redis не останавливают обработку.
	store.err, kafka.Err, snap.err = errors.New("pg"), errors.New("kafka"), errors.New("redis")
	target := geo.Vec3{E: 400, N: 500, U: 100}
	for i := range 5 {
		at := t0.Add(time.Duration(i) * 100 * time.Millisecond)
		for _, p := range []string{"p1", "p2"} {
			if err := s.HandleObservation(ctx, msg(t, sees(p, 1, target, at, 0))); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.Tick(ctx, t0.Add(time.Minute))
	if _, err := s.ListActiveTracks(ctx, nil); status.Code(err) != codes.Internal {
		t.Fatal(err)
	}
	if _, err := s.GetTrack(ctx, &pb.GetTrackRequest{Id: "x"}); status.Code(err) != codes.Internal {
		t.Fatal(err)
	}
	store.err = nil
	if _, err := s.GetTrack(ctx, &pb.GetTrackRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	if _, err := s.GetTrack(ctx, &pb.GetTrackRequest{Id: "x"}); status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { s.Run(runCtx, 10*time.Millisecond); close(done) }()
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done
}

func TestParseZonesAndLatLon(t *testing.T) {
	zones, err := ParseZones(" a:56.67:12.86:100 ; ;b:56.68:12.86:50", frame)
	if err != nil || len(zones) != 2 || zones[0].Name != "a" || zones[1].Radius != 50 {
		t.Fatal(zones, err)
	}
	if zones[1].Center.N < 1000 {
		t.Fatalf("центр зоны b: %v", zones[1].Center)
	}
	for _, bad := range []string{"a:1:2", "a:x:2:3"} {
		if _, err := ParseZones(bad, frame); err == nil {
			t.Fatalf("%q: ждали ошибку", bad)
		}
	}
	ll, err := ParseLatLon("56.67, 12.86, 20")
	if err != nil || ll.Alt != 20 {
		t.Fatal(ll, err)
	}
	for _, bad := range []string{"1", "1,2,3,4", "a,b"} {
		if _, err := ParseLatLon(bad); err == nil {
			t.Fatalf("%q: ждали ошибку", bad)
		}
	}
}

type fakeCache struct {
	post *pb.Post
	err  error
	hits int
}

func (f *fakeCache) Get(context.Context, string) (*pb.Post, bool, error) {
	f.hits++
	return f.post, f.post != nil, f.err
}

type fakeRegistry struct {
	calls int
	err   error
}

func (f *fakeRegistry) GetPost(_ context.Context, id string) (*pb.Post, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &pb.Post{Id: id}, nil
}

func TestCachedPosts(t *testing.T) {
	now := t0
	cache, reg := &fakeCache{}, &fakeRegistry{}
	c := NewCachedPosts(cache, reg, 10*time.Second, func() time.Time { return now })
	ctx := context.Background()
	for range 3 {
		if p, err := c.Post(ctx, "p1"); err != nil || p.Id != "p1" {
			t.Fatal(p, err)
		}
	}
	if reg.calls != 1 || cache.hits != 1 {
		t.Fatalf("registry %d, redis %d: память процесса не работает", reg.calls, cache.hits)
	}
	now = now.Add(time.Minute)
	cache.post = &pb.Post{Id: "p1", Name: "из redis"}
	if p, _ := c.Post(ctx, "p1"); p.Name != "из redis" {
		t.Fatal("после истечения не перечитан кэш")
	}
	now = now.Add(time.Minute)
	cache.post, cache.err, reg.err = nil, errors.New("redis down"), errors.New("registry down")
	if _, err := c.Post(ctx, "p1"); err == nil {
		t.Fatal("ждали ошибку")
	}
	if NewCachedPosts(cache, reg, time.Second, nil).now == nil {
		t.Fatal("now по умолчанию")
	}
}

func strconvFormat(f float64) string { return strconv.FormatFloat(f, 'f', 8, 64) }

type stubPostRegistry struct {
	pb.PostRegistryClient
}

func (stubPostRegistry) GetPost(_ context.Context, in *pb.GetPostRequest, _ ...grpc.CallOption) (*pb.Post, error) {
	return &pb.Post{Id: in.Id}, nil
}

func TestGRPCRegistry(t *testing.T) {
	p, err := GRPCRegistry{Client: stubPostRegistry{}}.GetPost(context.Background(), "p7")
	if err != nil || p.Id != "p7" {
		t.Fatal(p, err)
	}
}
