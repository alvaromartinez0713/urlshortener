// Package cache provides the in-process cache engine backing the redirect
// read path.
package cache

import (
	"context"
	"sync"
	"time"

	"urlshortener/internal/redirect"
)

// DefaultTTL and DefaultMaxEntries are applied by NewMemory when the caller
// passes a non-positive value.
const (
	DefaultTTL = 5 * time.Minute

	DefaultMaxEntries = 10000
)

// Compile-time check that Memory satisfies the slice-owned redirect.Cache
// interface; a change there breaks the build here, where it is implemented.
var _ redirect.Cache = (*Memory)(nil)

// Memory is the in-memory cache engine. All exported methods are safe for
// concurrent use. It is a plain map behind sync.Mutex rather than sync.Map
// because the cap evictor must range over the whole map while excluding
// concurrent writers, which sync.Map has no primitive for.
type Memory struct {
	mu      sync.Mutex
	ttl     time.Duration
	max     int
	entries map[string]entry
}

// entry is one cached code; longURL is immutable, only the expiry ages.
type entry struct {
	longURL   string
	expiresAt time.Time
}

// NewMemory builds the cache over a TTL and a max-entries cap. A
// non-positive value falls back to its default rather than returning an
// error: bad knobs are already rejected in config, and a degraded cache
// degrades performance, never availability — it must never be able to break
// redirect construction.
func NewMemory(ttl time.Duration, maxEntries int) *Memory {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	return &Memory{
		ttl:     ttl,
		max:     maxEntries,
		entries: make(map[string]entry),
	}
}

// Get returns the target stored under code. found=false for an unknown and
// for an expired code; expired entries are deleted lazily, on read — no
// sweeper goroutine. The error is always nil and ctx unused: in-process map
// operations cannot fail; those results exist for engines that can (Redis).
func (m *Memory) Get(ctx context.Context, code string) (string, bool, error) {
	// The whole operation holds the write lock: a read-then-upgrade design
	// left a window in which a concurrent Put could replace an expired
	// entry with a live one between the delete and the re-check, still
	// reporting a miss. One acquisition makes that impossible.
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[code]
	if !ok {
		return "", false, nil
	}
	if time.Now().After(e.expiresAt) {
		delete(m.entries, code)
		return "", false, nil
	}
	return e.longURL, true, nil
}

// Put stores the target under code until now+ttl. When the map is full and
// code is not already present, room is made before storing: expired entries
// are swept first, then one live entry is evicted at random — Go's
// deliberately randomized map order makes range+delete a random pick, with
// no recency/frequency metadata to maintain. Overwriting an existing key
// never evicts: the replacement occupies the existing slot. The error is
// always nil and ctx unused (same rationale as Get).
func (m *Memory) Put(ctx context.Context, code string, longURL string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.entries[code]; !exists && len(m.entries) >= m.max {
		m.makeRoomLocked()
	}
	m.entries[code] = entry{longURL: longURL, expiresAt: time.Now().Add(m.ttl)}
	return nil
}

// makeRoomLocked brings len(entries) below max so one insert fits, using
// the expired-sweep-then-random-eviction policy of Put. The caller holds
// m.mu for writing.
func (m *Memory) makeRoomLocked() {
	// Pass 1 sweeps every expired entry; pass 2, only if still full, evicts
	// exactly one live entry at random.
	now := time.Now()
	for code, e := range m.entries {
		if now.After(e.expiresAt) {
			delete(m.entries, code)
		}
	}
	if len(m.entries) >= m.max {
		for code := range m.entries {
			delete(m.entries, code)
			break // exactly one slot is needed: we evict before inserting one
		}
	}
}
