package pgshards

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/fusion"
	"github.com/arijjia/skypost/internal/pgutil"
)

func count(t *testing.T, pool *pgxpool.Pool, table string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestShardedStore(t *testing.T) {
	// Два шарда — две схемы одной тестовой базы.
	s0, s1 := pgutil.TestPool(t), pgutil.TestPool(t)
	ctx := context.Background()
	if _, err := New(); err == nil {
		t.Fatal("хранилище без шардов")
	}
	store, err := New(s0, s1)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	// Наблюдения 20 постов расходятся по обоим шардам по hash(post_id).
	now := time.Now()
	perShard := [2]int{}
	for i := range 20 {
		post := fmt.Sprintf("post-%d", i)
		perShard[store.ShardOfPost(post)]++
		if err := store.SaveObservation(ctx, &pb.Observation{PostId: post, Seq: 1, TimeUnixMs: now.UnixMilli(), AzimuthDeg: 10}); err != nil {
			t.Fatal(err)
		}
	}
	if perShard[0] == 0 || perShard[1] == 0 {
		t.Fatalf("все посты на одном шарде: %v", perShard)
	}
	if count(t, s0, "observations") != perShard[0] || count(t, s1, "observations") != perShard[1] {
		t.Fatal("наблюдения легли не на свои шарды")
	}

	// Цели: каждая целиком на своём шарде, список собирается с обоих.
	ids := []string{"trk-1", "trk-2", "trk-3", "trk-4", "trk-5"}
	for i, id := range ids {
		tr := &pb.Track{Id: id, State: pb.TrackState_TRACK_STATE_CONFIRMED, TargetClass: pb.TargetClass_TARGET_CLASS_DRONE,
			FirstSeenUnixMs: now.UnixMilli(), PostIds: []string{"p1", "p2"}, SpeedMps: float64(i),
			Last: &pb.TrackPoint{TimeUnixMs: now.UnixMilli(), Latitude: 56, Longitude: 12, AltitudeM: 100}}
		for j := range 3 {
			p := &pb.TrackPoint{TimeUnixMs: now.Add(time.Duration(j) * time.Second).UnixMilli(), Latitude: 56, Longitude: 12, AltitudeM: float64(j)}
			if err := store.SaveTrack(ctx, tr, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	if count(t, s0, "tracks")+count(t, s1, "tracks") != 5 || count(t, s0, "tracks") == 0 || count(t, s1, "tracks") == 0 {
		t.Fatal("цели не разошлись по шардам")
	}
	active, err := store.ListActive(ctx)
	if err != nil || len(active) != 5 || active[0].Id != "trk-1" || active[4].Id != "trk-5" {
		t.Fatal(active, err)
	}
	got, err := store.GetTrack(ctx, "trk-3", 2)
	if err != nil || len(got.Points) != 2 || got.Points[1].AltitudeM != 2 || got.TargetClass != pb.TargetClass_TARGET_CLASS_DRONE {
		t.Fatal(got, err)
	}

	// Потерянная цель пропадает из активных.
	lost := &pb.Track{Id: "trk-2", State: pb.TrackState_TRACK_STATE_LOST, Last: &pb.TrackPoint{TimeUnixMs: now.UnixMilli()}}
	if err := store.SaveTrack(ctx, lost, nil); err != nil {
		t.Fatal(err)
	}
	if active, _ = store.ListActive(ctx); len(active) != 4 {
		t.Fatalf("активных %d", len(active))
	}
	if err := store.SaveTrack(ctx, &pb.Track{Id: "x"}, nil); err == nil {
		t.Fatal("цель без положения сохранена")
	}
	if _, err := store.GetTrack(ctx, "нет", 10); !errors.Is(err, fusion.ErrNotFound) {
		t.Fatal(err)
	}
	if store.ShardOfTrack("trk-1") > 1 {
		t.Fatal("номер шарда")
	}

	s1.Close()
	if _, err := store.ListActive(ctx); err == nil {
		t.Fatal("ждали ошибку упавшего шарда")
	}
}
