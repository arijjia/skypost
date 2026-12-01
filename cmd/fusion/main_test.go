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

// Смоук-тест: два шарда (две схемы тестовой базы), Redis в памяти,
// настоящий Kafka; TrackQuery отвечает по gRPC.
func TestRun(t *testing.T) {
	kafka := testenv.Kafka(t)
	addr := testenv.FreeAddr(t)
	t.Setenv("SHARD_URLS", pgutil.TestURL(t)+","+pgutil.TestURL(t))
	t.Setenv("REDIS_ADDR", miniredis.RunT(t).Addr())
	t.Setenv("KAFKA_BROKERS", kafka)
	t.Setenv("REGISTRY_ADDR", testenv.FreeAddr(t)) // registry не нужен, пока нет наблюдений
	t.Setenv("GRPC_ADDR", addr)
	t.Setenv("ZONES", "Склад:56.673:12.859:80")
	stop := testenv.Run(t, run)
	defer stop()

	client := pb.NewTrackQueryClient(testenv.Dial(t, addr, 60*time.Second))
	resp, err := client.ListActiveTracks(context.Background(), &pb.ListActiveTracksRequest{})
	if err != nil || len(resp.Tracks) != 0 {
		t.Fatal(resp, err)
	}
}

func TestRunConfigErrors(t *testing.T) {
	cases := map[string]map[string]string{
		"начало":     {"ORIGIN": "x"},
		"зона":       {"ORIGIN": "56,12", "ZONES": "a:b"},
		"нет шардов": {"ORIGIN": "56,12", "ZONES": "", "SHARD_URLS": "postgres://u:p@127.0.0.1:1/x?connect_timeout=1"},
	}
	for name, env := range cases {
		t.Run(name, func(t *testing.T) {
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
