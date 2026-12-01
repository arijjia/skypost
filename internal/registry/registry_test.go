package registry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

type fakeStore struct {
	posts map[string]*pb.Post
	gets  int
	err   error
}

func (f *fakeStore) Get(_ context.Context, id string) (*pb.Post, error) {
	f.gets++
	if f.err != nil {
		return nil, f.err
	}
	p, ok := f.posts[id]
	if !ok {
		return nil, ErrNotFound
	}
	return p, nil
}

func (f *fakeStore) List(context.Context) ([]*pb.Post, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []*pb.Post
	for _, p := range f.posts {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeStore) Upsert(_ context.Context, p *pb.Post) (*pb.Post, error) {
	if f.err != nil {
		return nil, f.err
	}
	f.posts[p.Id] = p
	return p, nil
}

type fakeCache struct {
	posts   map[string]*pb.Post
	deleted []string
	err     error
}

func (f *fakeCache) Get(_ context.Context, id string) (*pb.Post, bool, error) {
	if f.err != nil {
		return nil, false, f.err
	}
	p, ok := f.posts[id]
	return p, ok, nil
}

func (f *fakeCache) Set(_ context.Context, p *pb.Post) error {
	if f.err != nil {
		return f.err
	}
	f.posts[p.Id] = p
	return nil
}

func (f *fakeCache) Delete(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	if f.err != nil {
		return f.err
	}
	delete(f.posts, id)
	return nil
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func validPost(id string) *pb.Post {
	return &pb.Post{Id: id, Latitude: 56.67, Longitude: 12.86, Camera: &pb.Camera{
		AzimuthDeg: 90, ElevationDeg: 20, HfovDeg: 60, Width: 640, Height: 512,
	}}
}

func setup() (*Server, *fakeStore, *fakeCache) {
	store := &fakeStore{posts: map[string]*pb.Post{"p1": validPost("p1")}}
	cache := &fakeCache{posts: map[string]*pb.Post{}}
	now := func() time.Time { return time.UnixMilli(1000) }
	return NewServer(store, cache, quiet, now), store, cache
}

func code(err error) codes.Code { return status.Code(err) }

func TestGetPostCachesAfterStore(t *testing.T) {
	s, store, cache := setup()
	ctx := context.Background()
	for range 3 {
		p, err := s.GetPost(ctx, &pb.GetPostRequest{Id: "p1"})
		if err != nil || p.Id != "p1" {
			t.Fatal(p, err)
		}
	}
	if store.gets != 1 {
		t.Fatalf("к базе обратились %d раз, ждали 1", store.gets)
	}
	if _, ok := cache.posts["p1"]; !ok {
		t.Fatal("пост не попал в кэш")
	}
}

func TestGetPostErrors(t *testing.T) {
	s, store, cache := setup()
	ctx := context.Background()
	if _, err := s.GetPost(ctx, &pb.GetPostRequest{}); code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	if _, err := s.GetPost(ctx, &pb.GetPostRequest{Id: "nope"}); code(err) != codes.NotFound {
		t.Fatal(err)
	}
	// Redis упал — читаем из базы.
	cache.err = errors.New("redis down")
	if p, err := s.GetPost(ctx, &pb.GetPostRequest{Id: "p1"}); err != nil || p.Id != "p1" {
		t.Fatal(p, err)
	}
	store.err = errors.New("pg down")
	if _, err := s.GetPost(ctx, &pb.GetPostRequest{Id: "p1"}); code(err) != codes.Internal {
		t.Fatal(err)
	}
}

func TestListPosts(t *testing.T) {
	s, store, _ := setup()
	resp, err := s.ListPosts(context.Background(), &pb.ListPostsRequest{})
	if err != nil || len(resp.Posts) != 1 {
		t.Fatal(resp, err)
	}
	store.err = errors.New("pg down")
	if _, err := s.ListPosts(context.Background(), &pb.ListPostsRequest{}); code(err) != codes.Internal {
		t.Fatal(err)
	}
}

func TestUpsertInvalidatesCache(t *testing.T) {
	s, store, cache := setup()
	ctx := context.Background()
	_, _ = s.GetPost(ctx, &pb.GetPostRequest{Id: "p1"}) // прогреть кэш

	changed := validPost("p1")
	changed.Camera.AzimuthDeg = 180
	saved, err := s.UpsertPost(ctx, &pb.UpsertPostRequest{Post: changed})
	if err != nil {
		t.Fatal(err)
	}
	if saved.UpdatedUnixMs != 1000 || changed.UpdatedUnixMs != 0 {
		t.Fatal("время обновления: ставится на копии")
	}
	if len(cache.deleted) != 1 || cache.deleted[0] != "p1" {
		t.Fatalf("кэш не сброшен: %v", cache.deleted)
	}
	got, _ := s.GetPost(ctx, &pb.GetPostRequest{Id: "p1"})
	if got.Camera.AzimuthDeg != 180 {
		t.Fatal("после Upsert отдана старая калибровка")
	}
	if !proto.Equal(store.posts["p1"], saved) {
		t.Fatal("в базе не то")
	}
}

func TestUpsertErrors(t *testing.T) {
	s, store, cache := setup()
	ctx := context.Background()
	if _, err := s.UpsertPost(ctx, &pb.UpsertPostRequest{Post: &pb.Post{}}); code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	cache.err = errors.New("redis down")
	if _, err := s.UpsertPost(ctx, &pb.UpsertPostRequest{Post: validPost("p2")}); err != nil {
		t.Fatalf("сбой кэша не должен ломать запись: %v", err)
	}
	store.err = errors.New("pg down")
	if _, err := s.UpsertPost(ctx, &pb.UpsertPostRequest{Post: validPost("p3")}); code(err) != codes.Internal {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	mod := func(f func(*pb.Post)) *pb.Post { p := validPost("x"); f(p); return p }
	cases := []struct {
		name string
		post *pb.Post
		want string
	}{
		{"нормальный", validPost("x"), ""},
		{"без камеры", mod(func(p *pb.Post) { p.Camera = nil }), ""},
		{"nil", nil, "не передан"},
		{"пустой id", mod(func(p *pb.Post) { p.Id = " " }), "пустой id"},
		{"широта", mod(func(p *pb.Post) { p.Latitude = 91 }), "широта"},
		{"долгота", mod(func(p *pb.Post) { p.Longitude = -181 }), "долгота"},
		{"угол обзора", mod(func(p *pb.Post) { p.Camera.HfovDeg = 0 }), "угол обзора"},
		{"азимут", mod(func(p *pb.Post) { p.Camera.AzimuthDeg = 360 }), "азимут"},
		{"угол места", mod(func(p *pb.Post) { p.Camera.ElevationDeg = 95 }), "угол места"},
		{"кадр", mod(func(p *pb.Post) { p.Camera.Width = 0 }), "размер кадра"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := Validate(c.post)
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, ждали %q", err, c.want)
			}
		})
	}
}

func TestNewServerDefaults(t *testing.T) {
	s := NewServer(&fakeStore{}, &fakeCache{}, nil, nil)
	if s.log == nil || s.now == nil {
		t.Fatal("значения по умолчанию")
	}
}
