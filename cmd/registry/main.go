// Сервис registry: реестр постов и калибровки камер.
//
// Переменные окружения:
//
//	GRPC_ADDR     адрес gRPC (по умолчанию :9001)
//	DATABASE_URL  PostgreSQL реестра
//	REDIS_ADDR    Redis для кэша постов
//	SEED_FILE     JSON со списком постов, загружается при старте (необязательно)
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/app"
	"github.com/arijjia/skypost/internal/env"
	"github.com/arijjia/skypost/internal/pgutil"
	"github.com/arijjia/skypost/internal/postcache"
	"github.com/arijjia/skypost/internal/registry"
	"github.com/arijjia/skypost/internal/registry/pgstore"
)

func main() {
	log := app.Logger("registry")
	ctx, stop := app.SignalContext()
	defer stop()
	if err := run(ctx); err != nil {
		log.Error("остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	log := app.Logger("registry")
	pool, err := pgutil.Connect(ctx, env.String("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/registry"), time.Minute)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pgutil.Migrate(ctx, pool, pgstore.Migrations()); err != nil {
		return err
	}
	rdb := redis.NewClient(&redis.Options{Addr: env.String("REDIS_ADDR", "localhost:6379")})
	defer rdb.Close()

	srv := registry.NewServer(pgstore.New(pool), postcache.New(rdb, postcache.DefaultTTL), log, nil)
	if path := env.String("SEED_FILE", ""); path != "" {
		if err := registry.SeedFile(ctx, srv, path); err != nil {
			return fmt.Errorf("загрузка %s: %w", path, err)
		}
		log.Info("посты загружены", "file", path)
	}
	g := app.NewGRPCServer()
	pb.RegisterPostRegistryServer(g, srv)
	return app.ServeGRPC(ctx, g, env.String("GRPC_ADDR", ":9001"), log)
}
