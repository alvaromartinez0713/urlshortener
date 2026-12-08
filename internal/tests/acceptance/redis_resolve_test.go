package acceptance_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"urlshortener/internal/redirect"
	redisdriver "urlshortener/internal/drivers/redis"
	kit "urlshortener/internal/tests/kit"
)

// TestResolveServesFromRedis verifies a Redis-backed redirect use case serving
// a cached hit through the same port it serves from the in-process engine.
func TestResolveServesFromRedis(t *testing.T) {
	srv := miniredis.RunT(t)
	rc, err := redisdriver.New(context.Background(), srv.Addr(), "", time.Minute, 1000)
	if err != nil {
		t.Fatalf("redisdriver.New: %v", err)
	}

	redirectUC := redirect.NewUseCase(&kit.RecordingFinder{}, rc)
	if err := rc.Put(context.Background(), "abc", redirect.Lookup{LongURL: "https://example.com/t"}); err != nil {
		t.Fatalf("Put: %v", err)
	}

	r, err := redirectUC.Resolve(context.Background(), "abc")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if r.LongURL() != "https://example.com/t" {
		t.Fatalf("resolved %q, want https://example.com/t", r.LongURL())
	}
}

// TestResolveDegradesOnRedisDown verifies the cache-first contract: when Redis
// fails, the use case silently falls back to the finder instead of failing.
func TestResolveDegradesOnRedisDown(t *testing.T) {
	srv := miniredis.RunT(t)
	rc, err := redisdriver.New(context.Background(), srv.Addr(), "", time.Minute, 1000)
	if err != nil {
		t.Fatalf("redisdriver.New: %v", err)
	}
	srv.Close() // kill Redis after healthy construction

	finder := (&kit.RecordingFinder{}).Solved("abc", "https://example.com/target")
	redirectUC := redirect.NewUseCase(finder, rc)

	r, err := redirectUC.Resolve(context.Background(), "abc")
	if err != nil {
		t.Fatalf("Resolve must degrade on cache failure, got %v", err)
	}
	if r.LongURL() != "https://example.com/target" {
		t.Fatalf("resolved %q, want the finder's target", r.LongURL())
	}
}
