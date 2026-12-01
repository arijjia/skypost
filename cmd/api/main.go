// Сервис api: REST, Swagger UI, админка.
//
// Переменные окружения:
//
//	HTTP_ADDR      адрес HTTP (по умолчанию :8080)
//	REGISTRY_ADDR  адрес gRPC registry
//	FUSION_ADDR    адрес gRPC fusion (TrackQuery)
//	REDIS_ADDR     Redis со снимком активных целей
//	KAFKA_BROKERS  брокеры Kafka (alerts, node-status)
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/api"
	"github.com/arijjia/skypost/internal/app"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/env"
	"github.com/arijjia/skypost/internal/snapshot"
)

func main() {
	ctx, stop := app.SignalContext()
	defer stop()
	if err := run(ctx); err != nil {
		app.Logger("api").Error("остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func dial(addr string) (*grpc.ClientConn, error) {
	return grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
}

func run(ctx context.Context) error {
	log := app.Logger("api")
	regConn, err := dial(env.String("REGISTRY_ADDR", "localhost:9001"))
	if err != nil {
		return err
	}
	defer regConn.Close()
	fusionConn, err := dial(env.String("FUSION_ADDR", "localhost:9002"))
	if err != nil {
		return err
	}
	defer fusionConn.Close()
	rdb := redis.NewClient(&redis.Options{Addr: env.String("REDIS_ADDR", "localhost:6379")})
	defer rdb.Close()

	s := &api.Server{
		Registry: pb.NewPostRegistryClient(regConn),
		Tracks:   pb.NewTrackQueryClient(fusionConn),
		Snapshot: snapshot.New(rdb),
		Alerts:   api.NewAlerts(500),
		Mesh:     api.NewMesh(),
		Log:      log,
	}
	brokers := env.List("KAFKA_BROKERS", "localhost:9092")
	go func() {
		if err := bus.EnsureTopics(ctx, brokers, 3, bus.TopicAlerts, bus.TopicNodeStatus); err != nil {
			log.Error("топики Kafka", "err", err)
			return
		}
		go func() { _ = bus.Consume(ctx, brokers, bus.TopicAlerts, "api-alerts", log, s.HandleAlert) }()
		_ = bus.Consume(ctx, brokers, bus.TopicNodeStatus, "api-node-status", log, s.HandleNodeStatus)
	}()

	srv := &http.Server{Addr: env.String("HTTP_ADDR", ":8080"), Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("api слушает", "addr", srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
