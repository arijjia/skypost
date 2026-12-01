package postcache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

func TestCache(t *testing.T) {
	ctx := context.Background()
	srv := miniredis.RunT(t)
	c := New(redis.NewClient(&redis.Options{Addr: srv.Addr()}), time.Minute)

	if _, ok, err := c.Get(ctx, "p1"); ok || err != nil {
		t.Fatalf("пустой кэш: ok=%v err=%v", ok, err)
	}
	post := &pb.Post{Id: "p1", Name: "Пост 1", Latitude: 56.6}
	if err := c.Set(ctx, post); err != nil {
		t.Fatal(err)
	}
	if ttl := srv.TTL(Key("p1")); ttl != time.Minute {
		t.Fatalf("TTL %v", ttl)
	}
	got, ok, err := c.Get(ctx, "p1")
	if err != nil || !ok || !proto.Equal(got, post) {
		t.Fatalf("Get = %v %v %v", got, ok, err)
	}
	if err := c.Delete(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := c.Get(ctx, "p1"); ok {
		t.Fatal("запись не удалена")
	}

	// Мусор в ключе — ошибка разбора, а не паника.
	_ = srv.Set(Key("bad"), "\xff\xff")
	if _, _, err := c.Get(ctx, "bad"); err == nil {
		t.Fatal("ждали ошибку разбора")
	}
	srv.Close()
	if _, _, err := c.Get(ctx, "p1"); err == nil {
		t.Fatal("ждали ошибку соединения")
	}
	if err := c.Set(ctx, post); err == nil {
		t.Fatal("ждали ошибку соединения")
	}
}
