// Агент узла mesh-сети.
//
// Переменные окружения:
//
//	NODE_ID         идентификатор узла (совпадает с id поста в registry)
//	MESH_ADDR       UDP-адрес узла (по умолчанию :7000)
//	PEERS           адреса соседей через запятую: host:port
//	GATEWAY         1 — узел-шлюз, публикует в Kafka
//	KAFKA_BROKERS   брокеры Kafka (для шлюза)
//	GRPC_ADDR       адрес ObservationSink (по умолчанию :9100)
//	STATUS_INTERVAL как часто рассылать своё состояние (по умолчанию 5s)
package main

import (
	"context"
	"errors"
	"os"
	"time"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/agent"
	"github.com/arijjia/skypost/internal/app"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/env"
	"github.com/arijjia/skypost/internal/mesh"
	"github.com/arijjia/skypost/internal/meshnet"
)

func main() {
	ctx, stop := app.SignalContext()
	defer stop()
	if err := run(ctx); err != nil {
		app.Logger("node-agent").Error("остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	id := env.String("NODE_ID", "")
	if id == "" {
		return errors.New("не задан NODE_ID")
	}
	gateway := env.Bool("GATEWAY", false)
	log := app.Logger("node-agent").With("node", id, "gateway", gateway)

	tr, err := meshnet.Listen(env.String("MESH_ADDR", ":7000"))
	if err != nil {
		return err
	}
	defer tr.Close()
	peers := env.List("PEERS", "")

	var pub bus.Publisher
	if gateway {
		k := bus.NewKafka(env.List("KAFKA_BROKERS", "localhost:9092"))
		defer k.Close()
		pub = k
	}
	a := agent.New(agent.Config{
		Mesh:           mesh.DefaultConfig(id, gateway),
		StatusInterval: env.Duration("STATUS_INTERVAL", 5*time.Second),
	}, tr, pub, log, nil)

	go func() {
		if err := tr.Serve(func(p mesh.Packet) { _ = a.Runner().Handle(p) }); err != nil {
			log.Error("приём UDP", "err", err)
		}
	}()
	// Соседи-контейнеры могут подняться позже: имена разрешаются заново.
	go func() {
		for {
			if err := tr.SetPeers(peers); err != nil {
				log.Debug("адреса соседей", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
	go a.Run(ctx)

	g := app.NewGRPCServer()
	pb.RegisterObservationSinkServer(g, a)
	log.Info("узел запущен", "mesh", tr.Addr().String(), "peers", peers)
	return app.ServeGRPC(ctx, g, env.String("GRPC_ADDR", ":9100"), log)
}
