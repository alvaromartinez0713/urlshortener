// Package cache provides the in-process cache engine backing the redirect read path.
package cache

import (
	"context"
	"sync"
	"time"

	"urlshortener/internal/redirect"
)

// DefaultTTL and DefaultMaxEntries are the defaults NewMemory applies when a caller passes a non-positive value.
const (
	DefaultTTL = 5 * time.Minute

	DefaultMaxEntries = 10000
)

var _ redirect.Cache = (*Memory)(nil)

// Memory is the in-memory cache engine; all exported methods are safe for concurrent use.
type Memory struct {
	mu      sync.Mutex
	ttl     time.Duration
	max     int
	entries map[string]entry
}

type entry struct {
	longURL   string
	expiresAt time.Time
}

// NewMemory builds the cache over a TTL and a max-entries cap, applying defaults for non-positive values.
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

// Get returns the lookup stored under code, reporting found=false for an unknown or expired code.
func (m *Memory) Get(ctx context.Context, code string) (redirect.Lookup, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[code]
	if !ok {
		return redirect.Lookup{}, false, nil
	}
	if time.Now().After(e.expiresAt) {
		delete(m.entries, code)
		return redirect.Lookup{}, false, nil
	}
	return redirect.Lookup{LongURL: e.longURL}, true, nil
}

// Put stores the lookup's target under code until its TTL expires, sweeping expired and then one random live entry when full.
func (m *Memory) Put(ctx context.Context, code string, lookup redirect.Lookup) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.entries[code]; !exists && len(m.entries) >= m.max {
		m.makeRoomLocked()
	}
	m.entries[code] = entry{longURL: lookup.LongURL, expiresAt: time.Now().Add(m.ttl)}
	return nil
}

func (m *Memory) makeRoomLocked() {
	now := time.Now()
	for code, e := range m.entries {
		if now.After(e.expiresAt) {
			delete(m.entries, code)
		}
	}
	if len(m.entries) >= m.max {
		for code := range m.entries {
			delete(m.entries, code)
			break
		}
	}
}
