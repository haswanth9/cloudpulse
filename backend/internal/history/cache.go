package history

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	client                 *redis.Client
	hits, misses, failures atomic.Uint64
}

type CacheStats struct {
	Status   string `json:"status"`
	Hits     uint64 `json:"hits"`
	Misses   uint64 `json:"misses"`
	Failures uint64 `json:"failures"`
}

func NewCache(addr string) *Cache {
	cache := &Cache{}
	if addr != "" {
		cache.client = redis.NewClient(&redis.Options{
			Addr: addr, PoolSize: 4, MaxRetries: -1, DialTimeout: 200 * time.Millisecond,
			ReadTimeout: 200 * time.Millisecond, WriteTimeout: 200 * time.Millisecond,
			ContextTimeoutEnabled: true,
		})
	}
	return cache
}

func (c *Cache) Close() {
	if c.client != nil {
		_ = c.client.Close()
	}
}

func (c *Cache) Get(ctx context.Context, key string, value any) string {
	if c.client == nil {
		return "BYPASS"
	}
	lookup, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	data, err := c.client.Get(lookup, key).Bytes()
	switch {
	case err == redis.Nil:
		c.misses.Add(1)
		return "MISS"
	case err != nil || len(data) > 512*1024 || json.Unmarshal(data, value) != nil:
		c.failures.Add(1)
		return "BYPASS"
	default:
		c.hits.Add(1)
		return "HIT"
	}
}

func (c *Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) {
	if c.client == nil {
		return
	}
	data, err := json.Marshal(value)
	if err != nil || len(data) > 512*1024 {
		return
	}
	write, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()
	if err := c.client.Set(write, key, data, ttl).Err(); err != nil {
		c.failures.Add(1)
	}
}

func (c *Cache) Health(ctx context.Context) CacheStats {
	stats := CacheStats{Status: "disabled", Hits: c.hits.Load(), Misses: c.misses.Load(), Failures: c.failures.Load()}
	if c.client != nil {
		probe, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		defer cancel()
		stats.Status = "healthy"
		if c.client.Ping(probe).Err() != nil {
			stats.Status = "unavailable"
		}
	}
	return stats
}
