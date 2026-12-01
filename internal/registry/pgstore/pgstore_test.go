package pgstore

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/pgutil"
	"github.com/arijjia/skypost/internal/registry"
)

func TestStore(t *testing.T) {
	pool := pgutil.TestPool(t)
	ctx := context.Background()
	if err := pgutil.Migrate(ctx, pool, Migrations()); err != nil {
		t.Fatal(err)
	}
	// Повторная миграция ничего не делает.
	if err := pgutil.Migrate(ctx, pool, Migrations()); err != nil {
		t.Fatal(err)
	}
	s := New(pool)

	if _, err := s.Get(ctx, "p1"); !errors.Is(err, registry.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	p := &pb.Post{Id: "p1", Name: "Пост 1", Latitude: 56.67, Longitude: 12.86, AltitudeM: 15, UpdatedUnixMs: 1700000000000,
		Camera: &pb.Camera{AzimuthDeg: 90, ElevationDeg: 20, HfovDeg: 60, Width: 640, Height: 512}}
	got, err := s.Upsert(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(got, p) {
		t.Fatalf("сохранено %v, ждали %v", got, p)
	}

	p.Camera.AzimuthDeg = 180
	p.Name = "Пост 1 (новый)"
	if got, err = s.Upsert(ctx, p); err != nil || got.Camera.AzimuthDeg != 180 || got.Name != p.Name {
		t.Fatal(got, err)
	}

	bare := &pb.Post{Id: "p0", Latitude: 1, Longitude: 2, UpdatedUnixMs: 1}
	if got, err = s.Upsert(ctx, bare); err != nil || got.Camera != nil {
		t.Fatal(got, err)
	}
	// Пост без камеры удаляет прежнюю калибровку.
	if got, err = s.Upsert(ctx, &pb.Post{Id: "p1", Latitude: 3, Longitude: 4, UpdatedUnixMs: 2}); err != nil || got.Camera != nil {
		t.Fatal(got, err)
	}
	list, err := s.List(ctx)
	if err != nil || len(list) != 2 || list[0].Id != "p0" || list[1].Id != "p1" {
		t.Fatal(list, err)
	}

	pool.Close()
	if _, err := s.List(ctx); err == nil {
		t.Fatal("ждали ошибку на закрытом пуле")
	}
	if _, err := s.Upsert(ctx, p); err == nil {
		t.Fatal("ждали ошибку на закрытом пуле")
	}
}
