// Package testenv — помощники для тестов бинарников: свободные порты,
// Kafka из окружения, ожидание готовности gRPC.
package testenv

import (
	"context"
	"net"
	"os"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// FreeAddr — свободный TCP-адрес на loopback.
func FreeAddr(t testing.TB) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// Kafka — адрес тестового брокера из SKYPOST_TEST_KAFKA, иначе тест пропускается.
func Kafka(t testing.TB) string {
	t.Helper()
	b := os.Getenv("SKYPOST_TEST_KAFKA")
	if b == "" {
		t.Skip("SKYPOST_TEST_KAFKA не задан: интеграционный тест пропущен")
	}
	return b
}

// Dial открывает gRPC-соединение и ждёт, пока сервер ответит SERVING.
func Dial(t testing.TB, addr string, timeout time.Duration) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	health := healthpb.NewHealthClient(conn)
	deadline := time.Now().Add(timeout)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		resp, err := health.Check(ctx, &healthpb.HealthCheckRequest{})
		cancel()
		if err == nil && resp.Status == healthpb.HealthCheckResponse_SERVING {
			return conn
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s не готов: %v", addr, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Run запускает run(ctx) в горутине; возвращает функцию остановки, которая
// отменяет контекст и проверяет, что run завершился без ошибки.
func Run(t testing.TB, run func(context.Context) error) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	return func() {
		t.Helper()
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("сервис завершился с ошибкой: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("сервис не остановился")
		}
	}
}
