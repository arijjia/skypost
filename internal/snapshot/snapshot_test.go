package snapshot

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

func TestSnapshot(t *testing.T) {
	srv := miniredis.RunT(t)
	s := New(redis.NewClient(&redis.Options{Addr: srv.Addr()}))
	ctx := context.Background()
	if _, ok, err := s.Load(ctx); ok || err != nil {
		t.Fatal(ok, err)
	}
	if err := s.Save(ctx, []*pb.Track{{Id: "a"}, {Id: "b"}}); err != nil {
		t.Fatal(err)
	}
	if srv.TTL(Key) != TTL {
		t.Fatal("TTL")
	}
	got, ok, err := s.Load(ctx)
	if err != nil || !ok || len(got) != 2 || got[1].Id != "b" {
		t.Fatal(got, ok, err)
	}
	_ = srv.Set(Key, "\xff")
	if _, _, err := s.Load(ctx); err == nil {
		t.Fatal("ждали ошибку разбора")
	}
	srv.Close()
	if _, _, err := s.Load(ctx); err == nil {
		t.Fatal("ждали ошибку соединения")
	}
}
