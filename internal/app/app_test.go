package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func TestServeGRPC(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if Logger("x") == nil {
		t.Fatal("Logger")
	}
	ctx, cancel := context.WithCancel(context.Background())
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- ServeListener(ctx, NewGRPCServer(), lis, log) }()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	resp, err := healthpb.NewHealthClient(conn).Check(context.Background(), &healthpb.HealthCheckRequest{})
	if err != nil || resp.Status != healthpb.HealthCheckResponse_SERVING {
		t.Fatal(resp, err)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("сервер не остановился")
	}

	if err := ServeGRPC(context.Background(), NewGRPCServer(), "bad addr", log); err == nil {
		t.Fatal("ждали ошибку адреса")
	}
	// Сервер, остановленный снаружи, завершает ServeListener без ошибки.
	s := NewGRPCServer()
	lis2, _ := net.Listen("tcp", "127.0.0.1:0")
	s.Stop()
	if err := ServeListener(context.Background(), s, lis2, log); err != nil {
		t.Fatal(err)
	}
	sigCtx, stop := SignalContext()
	stop()
	<-sigCtx.Done()
}
