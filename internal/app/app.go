// Package app — общий каркас бинарников: логгер, сигналы, gRPC-сервер.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

// Logger — JSON-логгер с именем сервиса.
func Logger(service string) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, nil)).With("service", service)
}

// SignalContext отменяется по SIGINT или SIGTERM (docker stop).
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// NewGRPCServer — сервер с проверкой здоровья и отражением (для grpcurl).
func NewGRPCServer(opts ...grpc.ServerOption) *grpc.Server {
	s := grpc.NewServer(opts...)
	healthpb.RegisterHealthServer(s, health.NewServer())
	reflection.Register(s)
	return s
}

// ServeGRPC слушает addr, пока не отменён ctx, затем мягко
// останавливается. Вызывающий регистрирует сервисы на s заранее.
func ServeGRPC(ctx context.Context, s *grpc.Server, addr string, log *slog.Logger) error {
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return ServeListener(ctx, s, lis, log)
}

// ServeListener — как ServeGRPC, но на готовом слушателе (для тестов).
func ServeListener(ctx context.Context, s *grpc.Server, lis net.Listener, log *slog.Logger) error {
	log.Info("gRPC слушает", "addr", lis.Addr().String())
	errc := make(chan error, 1)
	go func() { errc <- s.Serve(lis) }()
	select {
	case <-ctx.Done():
		s.GracefulStop()
		<-errc
		return nil
	case err := <-errc:
		if errors.Is(err, grpc.ErrServerStopped) {
			return nil
		}
		return err
	}
}
