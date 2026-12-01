// Package pgshards — хранилище fusion на нескольких шардах PostgreSQL.
//
//   - observations — шард по post_id: наблюдения одного поста лежат вместе,
//     разные посты пишутся в разные базы параллельно;
//   - tracks, track_points — шард по track_id: история цели читается из
//     одной базы.
//
// Список активных целей собирается со всех шардов параллельно.
package pgshards

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/fusion"
	"github.com/arijjia/skypost/internal/pgutil"
	"github.com/arijjia/skypost/internal/shard"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations — схема шарда.
func Migrations() fs.FS {
	sub, _ := fs.Sub(migrations, "migrations")
	return sub
}

// Store — хранилище на шардах.
type Store struct {
	router *shard.Router[*pgxpool.Pool]
	// ActiveWindow — цель, не обновлявшаяся дольше, не считается активной
	// (на случай, если fusion упал, не успев отметить её потерянной).
	ActiveWindow time.Duration
}

// New создаёт хранилище; порядок пулов задаёт номера шардов.
func New(pools ...*pgxpool.Pool) (*Store, error) {
	r, err := shard.New(pools...)
	if err != nil {
		return nil, err
	}
	return &Store{router: r, ActiveWindow: time.Minute}, nil
}

// Migrate применяет схему к каждому шарду.
func (s *Store) Migrate(ctx context.Context) error {
	return s.router.Each(ctx, func(ctx context.Context, _ int, p *pgxpool.Pool) error {
		return pgutil.Migrate(ctx, p, Migrations())
	})
}

// ShardOfPost и ShardOfTrack — номера шардов (для логов и тестов).
func (s *Store) ShardOfPost(postID string) int   { _, i := s.router.For(postID); return i }
func (s *Store) ShardOfTrack(trackID string) int { _, i := s.router.For(trackID); return i }

// SaveObservation пишет наблюдение на шард его поста.
func (s *Store) SaveObservation(ctx context.Context, o *pb.Observation) error {
	db, _ := s.router.For(o.GetPostId())
	_, err := db.Exec(ctx, `INSERT INTO observations
		(post_id, seq, observed_at, azimuth_deg, elevation_deg, target_class, local_track_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		o.GetPostId(), int64(o.GetSeq()), time.UnixMilli(o.GetTimeUnixMs()), o.GetAzimuthDeg(), o.GetElevationDeg(),
		int16(o.GetTargetClass()), o.GetLocalTrackId())
	return err
}

// SaveTrack обновляет цель и, если есть, добавляет точку — в одной
// транзакции на шарде цели.
func (s *Store) SaveTrack(ctx context.Context, t *pb.Track, point *pb.TrackPoint) error {
	db, _ := s.router.For(t.GetId())
	last := t.GetLast()
	if last == nil {
		return errors.New("цель без положения не сохраняется")
	}
	postIDs := t.GetPostIds()
	if postIDs == nil {
		postIDs = []string{} // nil ушёл бы в базу как NULL
	}
	return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO tracks
			(id, state, target_class, first_seen, last_seen, latitude, longitude, altitude_m, residual_m, speed_mps, post_ids)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (id) DO UPDATE SET state = $2, target_class = $3, last_seen = $5, latitude = $6,
				longitude = $7, altitude_m = $8, residual_m = $9, speed_mps = $10, post_ids = $11`,
			t.GetId(), int16(t.GetState()), int16(t.GetTargetClass()), time.UnixMilli(t.GetFirstSeenUnixMs()),
			time.UnixMilli(last.GetTimeUnixMs()), last.GetLatitude(), last.GetLongitude(), last.GetAltitudeM(),
			last.GetResidualM(), t.GetSpeedMps(), postIDs)
		if err != nil || point == nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO track_points (track_id, at, latitude, longitude, altitude_m, residual_m)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			t.GetId(), time.UnixMilli(point.GetTimeUnixMs()), point.GetLatitude(), point.GetLongitude(),
			point.GetAltitudeM(), point.GetResidualM())
		return err
	})
}

const selectTracks = `SELECT id, state, target_class, first_seen, last_seen, latitude, longitude, altitude_m,
	residual_m, speed_mps, post_ids FROM tracks`

func scanTrack(row pgx.Row) (*pb.Track, error) {
	var (
		t                pb.Track
		state, class     int16
		first, last      time.Time
		lat, lon, alt, r float64
	)
	if err := row.Scan(&t.Id, &state, &class, &first, &last, &lat, &lon, &alt, &r, &t.SpeedMps, &t.PostIds); err != nil {
		return nil, err
	}
	t.State = pb.TrackState(state)
	t.TargetClass = pb.TargetClass(class)
	t.FirstSeenUnixMs = first.UnixMilli()
	t.Last = &pb.TrackPoint{TimeUnixMs: last.UnixMilli(), Latitude: lat, Longitude: lon, AltitudeM: alt, ResidualM: r}
	return &t, nil
}

// ListActive собирает активные цели со всех шардов параллельно.
func (s *Store) ListActive(ctx context.Context) ([]*pb.Track, error) {
	since := time.Now().Add(-s.ActiveWindow)
	out, err := shard.Gather(ctx, s.router, func(ctx context.Context, db *pgxpool.Pool) ([]*pb.Track, error) {
		rows, err := db.Query(ctx, selectTracks+` WHERE state <> $1 AND last_seen > $2`,
			int16(pb.TrackState_TRACK_STATE_LOST), since)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var ts []*pb.Track
		for rows.Next() {
			t, err := scanTrack(rows)
			if err != nil {
				return nil, err
			}
			ts = append(ts, t)
		}
		return ts, rows.Err()
	})
	slices.SortFunc(out, func(a, b *pb.Track) int {
		switch {
		case a.Id < b.Id:
			return -1
		case a.Id > b.Id:
			return 1
		}
		return 0
	})
	return out, err
}

// GetTrack читает цель с историей (не больше limit последних точек).
func (s *Store) GetTrack(ctx context.Context, id string, limit int) (*pb.Track, error) {
	db, _ := s.router.For(id)
	t, err := scanTrack(db.QueryRow(ctx, selectTracks+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fusion.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT at, latitude, longitude, altitude_m, residual_m FROM (
		SELECT * FROM track_points WHERE track_id = $1 ORDER BY at DESC, id DESC LIMIT $2) p ORDER BY at, id`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p pb.TrackPoint
		var at time.Time
		if err := rows.Scan(&at, &p.Latitude, &p.Longitude, &p.AltitudeM, &p.ResidualM); err != nil {
			return nil, err
		}
		p.TimeUnixMs = at.UnixMilli()
		t.Points = append(t.Points, &p)
	}
	return t, rows.Err()
}
