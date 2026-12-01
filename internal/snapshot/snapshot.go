// Package snapshot — снимок активных целей в Redis (ключ tracks:active).
//
// fusion перезаписывает снимок раз в полсекунды, api отдаёт карту целей
// из него, не обращаясь к шардам.
package snapshot

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// Key — ключ снимка.
const Key = "tracks:active"

// TTL — если fusion остановился, устаревший снимок исчезнет сам.
const TTL = 30 * time.Second

// Store читает и пишет снимок.
type Store struct{ rdb redis.Cmdable }

// New создаёт хранилище снимка.
func New(rdb redis.Cmdable) *Store { return &Store{rdb: rdb} }

// Save перезаписывает снимок.
func (s *Store) Save(ctx context.Context, tracks []*pb.Track) error {
	data, err := proto.Marshal(&pb.ListActiveTracksResponse{Tracks: tracks})
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, Key, data, TTL).Err()
}

// Load читает снимок; ok = false, если его нет.
func (s *Store) Load(ctx context.Context) ([]*pb.Track, bool, error) {
	data, err := s.rdb.Get(ctx, Key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var resp pb.ListActiveTracksResponse
	if err := proto.Unmarshal(data, &resp); err != nil {
		return nil, false, err
	}
	return resp.GetTracks(), true, nil
}
