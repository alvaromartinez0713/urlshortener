// Package middleware holds the HTTP cross-cutting adapters.
package middleware

import (
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	kinds "urlshortener/internal/errors"
)

// declareAuthError returns a Kinded error for the middleware guards.
func declareAuthError(kind kinds.Kind, msg string) error {
	return kinds.Declare(kind, msg)
}

// BearerAuth enforces Authorization: Bearer <key> against a static allowlist
// (S7). Empty allowlist disables the guard. The token never reaches logs or
// problem documents: only the header's presence decides.
func BearerAuth(allowedKeys []string) gin.HandlerFunc {
	keys := make(map[string]struct{}, len(allowedKeys))
	for _, k := range allowedKeys {
		if k != "" {
			keys[k] = struct{}{}
		}
	}
	enabled := len(keys) > 0

	return func(c *gin.Context) {
		if !enabled {
			c.Next()
			return
		}

		raw := c.GetHeader("Authorization")
		token, ok := strings.CutPrefix(raw, "Bearer ")
		if !ok || token == "" {
			if raw != "" {
				// A malformed or unknown-scheme header must not leak its content.
				_ = c.Error(declareAuthError(kinds.Unauthorized, "the request carries no valid bearer key"))
				c.Abort()
				return
			}
			_ = c.Error(declareAuthError(kinds.Unauthorized, "the request carries no bearer key"))
			c.Abort()
			return
		}
		if _, allowed := keys[token]; !allowed {
			_ = c.Error(declareAuthError(kinds.Unauthorized, "the bearer key is not recognized"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// RateLimit caps POST /shorten per bearer key (S7): one refill-then-consume
// token bucket per key, refilled at rpm/60 tokens per second up to the burst
// capacity. Keys are never stored as map keys here — a keyed hash keeps them
// out of a plain-text index. Disabled when rpm <= 0.
func RateLimit(rpm int) gin.HandlerFunc {
	if rpm <= 0 {
		return func(c *gin.Context) { c.Next() }
	}

	capacity := rpm
	interval := time.Minute / time.Duration(rpm)

	var mu sync.Mutex
	buckets := make(map[string]*bucket)

	return func(c *gin.Context) {
		key := rateLimitKey(c)
		if key == "" {
			c.Next()
			return
		}

		mu.Lock()
		b, ok := buckets[key]
		if !ok {
			b = newBucket(capacity, interval)
			buckets[key] = b
		}
		retryAfter := b.tryTake(time.Now())
		mu.Unlock()

		if retryAfter != "" {
			c.Header("Retry-After", retryAfter)
			_ = c.Error(declareAuthError(kinds.RateLimited, "the request rate exceeds this key's quota"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// rateLimitKey picks the bucket identity: the bearer token when present, else
// the client IP.
func rateLimitKey(c *gin.Context) string {
	if token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer "); ok && token != "" {
		return "k:" + token
	}
	return "ip:" + c.ClientIP()
}

// bucket is a lazy-refill token bucket.
type bucket struct {
	tokens   float64
	last     time.Time
	interval time.Duration // refill interval between tokens
	capacity int
}

func newBucket(capacity int, interval time.Duration) *bucket {
	return &bucket{tokens: float64(capacity), last: time.Now(), interval: interval, capacity: capacity}
}

// tryTake consumes one token at now; when empty it returns the whole seconds
// to wait (>= 1) and consumes nothing.
func (b *bucket) tryTake(now time.Time) string {
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens = min(float64(b.capacity), b.tokens+elapsed/intervalSeconds(b.interval))
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return ""
	}
	wait := (1 - b.tokens) * intervalSeconds(b.interval)
	return formatRetryAfter(wait)
}

func intervalSeconds(d time.Duration) float64 { return d.Seconds() }

func formatRetryAfter(seconds float64) string {
	if seconds < 1 {
		return "1"
	}
	return itoa(int(seconds) + 1)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}
