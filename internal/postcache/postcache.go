// Package postcache — кэш постов в Redis под ключом post:{id}.
//
// Пишет и сбрасывает кэш registry (при UpsertPost), читает fusion: так
// fusion не ходит в registry по gRPC на каждое наблюдение.
package postcache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// DefaultTTL — время жизни записи: даже без сброса калибровка обновится
// не позже чем через 5 минут.
const DefaultTTL = 5 * time.Minute

// Key — ключ поста в Redis.
func Key(id string) string { return "post:" + id }

// Cache — кэш постов.
type Cache struct {
	rdb redis.Cmdable
	ttl time.Duration
}

// New создаёт кэш поверх клиента Redis.
func New(rdb redis.Cmdable, ttl time.Duration) *Cache {
	return &Cache{rdb: rdb, ttl: ttl}
}

// Get возвращает пост из кэша; ok = false, если записи нет.
func (c *Cache) Get(ctx context.Context, id string) (*pb.Post, bool, error) {
	data, err := c.rdb.Get(ctx, Key(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var post pb.Post
	if err := proto.Unmarshal(data, &post); err != nil {
		return nil, false, err
	}
	return &post, true, nil
}

// Set кладёт пост в кэш.
func (c *Cache) Set(ctx context.Context, post *pb.Post) error {
	data, err := proto.Marshal(post)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, Key(post.GetId()), data, c.ttl).Err()
}

// Delete сбрасывает запись поста.
func (c *Cache) Delete(ctx context.Context, id string) error {
	return c.rdb.Del(ctx, Key(id)).Err()
}
