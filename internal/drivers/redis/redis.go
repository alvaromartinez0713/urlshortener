// Package redisdriver provides the Redis implementation of the redirect
// slice's Cache port, enabling cache sharing across replicas (horizontal
// scaling). The in-process Memory engine remains available: which one backs
// the use case is a composition-root choice driven by configuration.
package redisdriver

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"urlshortener/internal/redirect"
)

// keyPrefix namespaces every key this engine writes; the port's codes never
// see it.
const keyPrefix = "urlshortener:redirect:"

// ttl caches the engine's construction setting for Put.
type Cache struct {
	client *redis.Client
	ttl    time.Duration
}

// New builds the Redis cache engine over an address ("host:port"), optional
// password, and the store TTL. It verifies the connection with a PING and
// returns a non-nil error when Redis is unreachable, so the process fails
// fast at startup instead of silently running degraded.
func New(ctx context.Context, addr, password string, ttl time.Duration, maxEntries int) (*Cache, error) {
	if ttl <= 0 {
		return nil, fmt.Errorf("redisdriver: ttl must be positive")
	}
	if maxEntries <= 0 {
		return nil, fmt.Errorf("redisdriver: maxEntries must be positive (eviction is configured at the server, size %d)", maxEntries)
	}

	client := redis.NewClient(&redis.Options{
		Addr:            addr,
		Password:        password,
		DialTimeout:     3 * time.Second,
		ReadTimeout:     500 * time.Millisecond,
		WriteTimeout:    500 * time.Millisecond,
		PoolSize:        16,
		ConnMaxLifetime: 5 * time.Minute,
	})

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redisdriver: ping %s: %w", addr, err)
	}

	return &Cache{client: client, ttl: ttl}, nil
}

// Get returns the lookup stored under code (found=false for unknown codes and for Redis errors, which the use case treats as cache misses).
func (c *Cache) Get(ctx context.Context, code string) (redirect.Lookup, bool, error) {
	value, err := c.client.Get(ctx, keyPrefix+code).Result()
	if err == redis.Nil {
		return redirect.Lookup{}, false, nil
	}
	if err != nil {
		return redirect.Lookup{}, false, fmt.Errorf("redisdriver: get: %w", err)
	}
	return redirect.Lookup{LongURL: value}, true, nil
}

// Put stores the lookup's target under code until the TTL expires.
func (c *Cache) Put(ctx context.Context, code string, lookup redirect.Lookup) error {
	if err := c.client.Set(ctx, keyPrefix+code, lookup.LongURL, c.ttl).Err(); err != nil {
		return fmt.Errorf("redisdriver: put: %w", err)
	}
	return nil
}

// Readiness verifies the Redis connection (for /readyz when Redis is the primary dependency).
func (c *Cache) Readiness(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

var _ redirect.Cache = (*Cache)(nil)
