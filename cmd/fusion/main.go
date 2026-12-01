// Сервис fusion: наблюдения постов → цели, тревоги.
//
// Переменные окружения:
//
//	GRPC_ADDR      адрес TrackQuery (по умолчанию :9002)
//	KAFKA_BROKERS  брокеры Kafka
//	SHARD_URLS     адреса шардов PostgreSQL через запятую (порядок = номер шарда)
//	REDIS_ADDR     Redis: кэш постов и снимок активных целей
//	REGISTRY_ADDR  адрес gRPC registry
//	ORIGIN         начало локальной системы: широта,долгота[,высота]
//	ZONES          охраняемые зоны: имя:широта:долгота:радиус_м;…
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/app"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/env"
	"github.com/arijjia/skypost/internal/fusion"
	"github.com/arijjia/skypost/internal/fusion/pgshards"
	"github.com/arijjia/skypost/internal/geo"
	"github.com/arijjia/skypost/internal/pgutil"
	"github.com/arijjia/skypost/internal/postcache"
	"github.com/arijjia/skypost/internal/snapshot"
)

func main() {
	ctx, stop := app.SignalContext()
	defer stop()
	if err := run(ctx); err != nil {
		app.Logger("fusion").Error("остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	log := app.Logger("fusion")
	origin, err := fusion.ParseLatLon(env.String("ORIGIN", "56.6700,12.8600,0"))
	if err != nil {
		return err
	}
	frame := geo.Frame{Origin: origin}
	zones, err := fusion.ParseZones(env.String("ZONES", ""), frame)
	if err != nil {
		return err
	}

	var pools []*pgxpool.Pool
	for i, url := range env.List("SHARD_URLS", "postgres://postgres:postgres@localhost:5433/fusion,postgres://postgres:postgres@localhost:5434/fusion") {
		p, err := pgutil.Connect(ctx, url, time.Minute)
		if err != nil {
			return fmt.Errorf("шард %d: %w", i, err)
		}
		defer p.Close()
		pools = append(pools, p)
	}
	store, err := pgshards.New(pools...)
	if err != nil {
		return err
	}
	if err := store.Migrate(ctx); err != nil {
		return err
	}

	rdb := redis.NewClient(&redis.Options{Addr: env.String("REDIS_ADDR", "localhost:6379")})
	defer rdb.Close()
	conn, err := grpc.NewClient(env.String("REGISTRY_ADDR", "localhost:9001"), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return err
	}
	defer conn.Close()
	posts := fusion.NewCachedPosts(postcache.New(rdb, postcache.DefaultTTL),
		fusion.GRPCRegistry{Client: pb.NewPostRegistryClient(conn)}, 10*time.Second, nil)

	brokers := env.List("KAFKA_BROKERS", "localhost:9092")
	kafka := bus.NewKafka(brokers)
	defer kafka.Close()

	prefix := fmt.Sprintf("trk%x", time.Now().Unix()%0xfffff)
	engine := fusion.NewEngine(fusion.DefaultParams(), frame, zones, prefix)
	svc := fusion.NewService(engine, store, posts, kafka, snapshot.New(rdb), log)

	go svc.Run(ctx, 500*time.Millisecond)
	if err := bus.EnsureTopics(ctx, brokers, 3, bus.TopicObservations, bus.TopicAlerts); err != nil {
		return fmt.Errorf("топики Kafka: %w", err)
	}
	go func() {
		if err := bus.Consume(ctx, brokers, bus.TopicObservations, "fusion", log, svc.HandleObservation); err != nil {
			log.Error("чтение наблюдений", "err", err)
		}
	}()

	g := app.NewGRPCServer()
	pb.RegisterTrackQueryServer(g, svc)
	log.Info("fusion запущен", "shards", len(pools), "zones", len(zones))
	return app.ServeGRPC(ctx, g, env.String("GRPC_ADDR", ":9002"), log)
}
