package main

import (
	"context"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/bus"
	"github.com/arijjia/skypost/internal/testenv"
)

// Смоук-тест шлюза: наблюдение, отправленное по gRPC, попадает в Kafka.
func TestGatewayPublishesToKafka(t *testing.T) {
	broker := testenv.Kafka(t)
	addr := testenv.FreeAddr(t)
	postID := "smoke-" + time.Now().Format("150405.000000")
	t.Setenv("NODE_ID", postID)
	t.Setenv("GATEWAY", "1")
	t.Setenv("KAFKA_BROKERS", broker)
	t.Setenv("MESH_ADDR", "127.0.0.1:0")
	t.Setenv("PEERS", "127.0.0.1:1,не-адрес")
	t.Setenv("GRPC_ADDR", addr)
	stop := testenv.Run(t, run)
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := bus.EnsureTopics(ctx, []string{broker}, 3, bus.TopicObservations); err != nil {
		t.Fatal(err)
	}
	stream, err := pb.NewObservationSinkClient(testenv.Dial(t, addr, 10*time.Second)).Push(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&pb.Observation{AzimuthDeg: 42, ElevationDeg: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.CloseAndRecv(); err != nil {
		t.Fatal(err)
	}

	r := kafka.NewReader(kafka.ReaderConfig{Brokers: []string{broker}, Topic: bus.TopicObservations,
		GroupID: "smoke-" + postID, StartOffset: kafka.FirstOffset, MaxWait: 200 * time.Millisecond})
	defer r.Close()
	for {
		m, err := r.ReadMessage(ctx)
		if err != nil {
			t.Fatalf("наблюдение не дошло до Kafka: %v", err)
		}
		if string(m.Key) != postID {
			continue
		}
		var o pb.Observation
		if err := proto.Unmarshal(m.Value, &o); err != nil || o.AzimuthDeg != 42 {
			t.Fatal(&o, err)
		}
		return
	}
}

func TestRunErrors(t *testing.T) {
	t.Setenv("NODE_ID", "")
	if err := run(context.Background()); err == nil {
		t.Fatal("без NODE_ID должен быть отказ")
	}
	t.Setenv("NODE_ID", "x")
	t.Setenv("MESH_ADDR", "bad address")
	if err := run(context.Background()); err == nil {
		t.Fatal("ждали ошибку адреса")
	}
}
