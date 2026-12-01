package fusion

import (
	"context"
	"sync"
	"time"

	pb "github.com/arijjia/skypost/gen/skypost/v1"
)

// PostCache — кэш постов в Redis (postcache.Cache).
type PostCache interface {
	Get(ctx context.Context, id string) (*pb.Post, bool, error)
}

// RegistryClient — нужная часть клиента PostRegistry.
type RegistryClient interface {
	GetPost(ctx context.Context, id string) (*pb.Post, error)
}

// CachedPosts ищет пост в трёх местах: память процесса (несколько секунд),
// Redis (общий кэш, сбрасывается registry при изменении), gRPC registry.
type CachedPosts struct {
	cache    PostCache
	registry RegistryClient
	ttl      time.Duration
	now      func() time.Time

	mu    sync.Mutex
	local map[string]localPost
}

type localPost struct {
	post *pb.Post
	at   time.Time
}

// NewCachedPosts создаёт источник постов; ttl — время жизни в памяти.
func NewCachedPosts(cache PostCache, registry RegistryClient, ttl time.Duration, now func() time.Time) *CachedPosts {
	if now == nil {
		now = time.Now
	}
	return &CachedPosts{cache: cache, registry: registry, ttl: ttl, now: now, local: map[string]localPost{}}
}

// Post возвращает пост по id.
func (c *CachedPosts) Post(ctx context.Context, id string) (*pb.Post, error) {
	c.mu.Lock()
	lp, ok := c.local[id]
	c.mu.Unlock()
	if ok && c.now().Sub(lp.at) < c.ttl {
		return lp.post, nil
	}
	post, found, err := c.cache.Get(ctx, id)
	if err != nil || !found {
		// Промах или сбой Redis — спрашиваем registry (он заодно прогреет кэш).
		post, err = c.registry.GetPost(ctx, id)
		if err != nil {
			return nil, err
		}
	}
	c.mu.Lock()
	c.local[id] = localPost{post, c.now()}
	c.mu.Unlock()
	return post, nil
}
