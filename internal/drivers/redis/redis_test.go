package redisdriver

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"

	"urlshortener/internal/redirect"
)

// newTestCache builds a Cache over a miniredis server, plus the server handle.
func newTestCache(t *testing.T) (*Cache, *miniredis.Miniredis) {
	t.Helper()
	srv := miniredis.RunT(t)
	c, err := New(context.Background(), srv.Addr(), "", time.Minute, 1000)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c, srv
}

// TestGetPutRoundTrip verifies Put then Get returns the stored target.
func TestGetPutRoundTrip(t *testing.T) {
	c, _ := newTestCache(t)
	ctx := context.Background()

	if err := c.Put(ctx, "abc", redirect.Lookup{LongURL: "https://example.com/t"}); err != nil {
		t.Fatalf("Put: %v", err)
	}
	value, found, err := c.Get(ctx, "abc")
	_ = value // Lookup struct now; assert LongURL below
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !found || value.LongURL != "https://example.com/t" {
		t.Fatalf("Get = (%v, %v), want stored target", value, found)
	}
}

// TestGetUnknownCode verifies found=false for a code never stored.
func TestGetUnknownCode(t *testing.T) {
	c, _ := newTestCache(t)
	_, found, err := c.Get(context.Background(), "missing")
	if err != nil || found {
		t.Fatalf("Get missing = (err %v, found %v), want nil,false", err, found)
	}
}

// TestKeysNamespacedDotCode verifies stored keys carry the engine prefix, so
// other services sharing the Redis instance cannot collide with a raw code.
func TestKeysNamespacedDotCode(t *testing.T) {
	c, srv := newTestCache(t)
	if err := c.Put(context.Background(), "abc", redirect.Lookup{LongURL: "https://example.com/t"}); err != nil {
		t.Fatal(err)
	}
	if val, err := srv.Get("urlshortener:redirect:abc"); err != nil || val == "" {
		t.Fatalf("key not namespaced; keys = %v, get err = %v", srv.Keys(), err)
	}
}

// TestPutRespectsTTL verifies entries expire after the configured TTL.
func TestPutRespectsTTL(t *testing.T) {
	c, srv := newTestCache(t)
	ctx := context.Background()
	if err := c.Put(ctx, "abc", redirect.Lookup{LongURL: "https://example.com/t"}); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := c.Get(ctx, "abc"); !found {
		t.Fatal("fresh entry not found")
	}

	srv.FastForward(2 * time.Minute)
	if _, found, _ := c.Get(ctx, "abc"); found {
		t.Fatal("entry survived its TTL")
	}
}

// TestGetErrorOnServerClose verifies a dead Redis yields an error (not a
// silent false), letting the caller decide degradation.
func TestGetErrorOnServerClose(t *testing.T) {
	c, srv := newTestCache(t)
	srv.Close()
	_, found, err := c.Get(context.Background(), "abc")
	if err == nil {
		t.Fatal("Get on closed server returned nil error")
	}
	if found {
		t.Fatal("Get on closed server reported found")
	}
	if !strings.Contains(err.Error(), "get") {
		t.Fatalf("error lacks the call context: %v", err)
	}
}

// TestNewUnreachableRedis verifies fail-fast construction.
func TestNewUnreachableRedis(t *testing.T) {
	_, err := New(context.Background(), "127.0.0.1:1", "", time.Minute, 1000)
	if err == nil {
		t.Fatal("New on unreachable Redis returned nil error")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected deadline error: %v", err)
	}
}
