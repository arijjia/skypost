// Package pgstore — хранилище реестра постов в PostgreSQL.
package pgstore

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
	"github.com/arijjia/skypost/internal/registry"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrations — схема базы реестра.
func Migrations() fs.FS {
	sub, _ := fs.Sub(migrations, "migrations")
	return sub
}

// Store — посты и камеры в PostgreSQL.
type Store struct{ pool *pgxpool.Pool }

// New создаёт хранилище.
func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const selectPosts = `SELECT p.id, p.name, p.latitude, p.longitude, p.altitude_m, p.updated_at,
	c.azimuth_deg, c.elevation_deg, c.hfov_deg, c.width, c.height
	FROM posts p LEFT JOIN cameras c ON c.post_id = p.id`

func scan(row pgx.Row) (*pb.Post, error) {
	var (
		p             pb.Post
		updated       time.Time
		az, el, hfov  *float64
		width, height *int32
	)
	if err := row.Scan(&p.Id, &p.Name, &p.Latitude, &p.Longitude, &p.AltitudeM, &updated,
		&az, &el, &hfov, &width, &height); err != nil {
		return nil, err
	}
	p.UpdatedUnixMs = updated.UnixMilli()
	if az != nil {
		p.Camera = &pb.Camera{AzimuthDeg: *az, ElevationDeg: *el, HfovDeg: *hfov, Width: *width, Height: *height}
	}
	return &p, nil
}

// Get возвращает пост или registry.ErrNotFound.
func (s *Store) Get(ctx context.Context, id string) (*pb.Post, error) {
	p, err := scan(s.pool.QueryRow(ctx, selectPosts+` WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, registry.ErrNotFound
	}
	return p, err
}

// List возвращает все посты по возрастанию id.
func (s *Store) List(ctx context.Context) ([]*pb.Post, error) {
	rows, err := s.pool.Query(ctx, selectPosts+` ORDER BY p.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*pb.Post
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Upsert создаёт или заменяет пост вместе с камерой в одной транзакции.
func (s *Store) Upsert(ctx context.Context, p *pb.Post) (*pb.Post, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO posts (id, name, latitude, longitude, altitude_m, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (id) DO UPDATE SET name = $2, latitude = $3, longitude = $4, altitude_m = $5, updated_at = $6`,
			p.GetId(), p.GetName(), p.GetLatitude(), p.GetLongitude(), p.GetAltitudeM(),
			time.UnixMilli(p.GetUpdatedUnixMs())); err != nil {
			return err
		}
		if p.GetCamera() == nil {
			_, err := tx.Exec(ctx, `DELETE FROM cameras WHERE post_id = $1`, p.GetId())
			return err
		}
		c := p.GetCamera()
		_, err := tx.Exec(ctx, `INSERT INTO cameras (post_id, azimuth_deg, elevation_deg, hfov_deg, width, height)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (post_id) DO UPDATE SET azimuth_deg = $2, elevation_deg = $3, hfov_deg = $4, width = $5, height = $6`,
			p.GetId(), c.GetAzimuthDeg(), c.GetElevationDeg(), c.GetHfovDeg(), c.GetWidth(), c.GetHeight())
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.Get(ctx, p.GetId())
}
