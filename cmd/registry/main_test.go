package main

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/pgutil"
	"github.com/arijjia/skypost/internal/testenv"
)

// Смоук-тест бинарника: настоящий PostgreSQL, Redis в памяти, посты из
// deploy/posts.json, запрос по gRPC.
func TestRun(t *testing.T) {
	addr := testenv.FreeAddr(t)
	t.Setenv("DATABASE_URL", pgutil.TestURL(t))
	t.Setenv("REDIS_ADDR", miniredis.RunT(t).Addr())
	t.Setenv("GRPC_ADDR", addr)
	t.Setenv("SEED_FILE", "../../deploy/posts.json")
	stop := testenv.Run(t, run)
	defer stop()

	client := pb.NewPostRegistryClient(testenv.Dial(t, addr, 20*time.Second))
	ctx := context.Background()
	posts, err := client.ListPosts(ctx, &pb.ListPostsRequest{})
	if err != nil || len(posts.Posts) != 4 {
		t.Fatalf("посты из SEED_FILE: %v %v", posts, err)
	}
	p, err := client.GetPost(ctx, &pb.GetPostRequest{Id: "post-1"})
	if err != nil || p.Camera.GetHfovDeg() == 0 {
		t.Fatal(p, err)
	}
}

func TestRunErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"нет базы":     {"DATABASE_URL": "postgres://u:p@127.0.0.1:1/x?connect_timeout=1"},
		"плохой посев": {"SEED_FILE": "нет-такого.json"},
		"плохой адрес": {"GRPC_ADDR": "bad address"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := env["DATABASE_URL"]; !ok {
				t.Setenv("DATABASE_URL", pgutil.TestURL(t))
			}
			t.Setenv("REDIS_ADDR", miniredis.RunT(t).Addr())
			t.Setenv("GRPC_ADDR", testenv.FreeAddr(t))
			t.Setenv("SEED_FILE", "")
			for k, v := range env {
				t.Setenv(k, v)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := run(ctx); err == nil {
				t.Fatal("ждали ошибку")
			}
		})
	}
}
