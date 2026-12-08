package kit

import (
	"context"
	"errors"
	"sync"
	"time"

	"urlshortener/internal/redirect"
)

// RecordingFinder is a hand-written redirect.Finder that resolves codes against a canned table and records lookups.
type RecordingFinder struct {
	solved map[string]redirect.Lookup
	// Lookups is the lookup log, in order.
	Lookups []string
}

func (f *RecordingFinder) Resolve(_ context.Context, code string) (redirect.Lookup, error) {
	f.Lookups = append(f.Lookups, code)
	lookup, ok := f.solved[code]
	if !ok {
		return redirect.Lookup{}, redirect.NotFound
	}
	return lookup, nil
}

// Solved is the fluent construction helper for the fake's table (never-expiring link).
func (f *RecordingFinder) Solved(code, target string) *RecordingFinder {
	return f.SolvedExpiring(code, target, nil)
}

// SolvedExpiring stores a lookup with an optional link expiry (nil = never).
func (f *RecordingFinder) SolvedExpiring(code, target string, expiresAt *time.Time) *RecordingFinder {
	if f.solved == nil {
		f.solved = map[string]redirect.Lookup{}
	}
	f.solved[code] = redirect.Lookup{LongURL: target, ExpiresAt: expiresAt}
	return f
}

// NotFoundErr is the canned not-found error for error injection.
var NotFoundErr = redirect.NotFound

// ErringFinder always fails with the given error.
type ErringFinder struct{ TheErr error }

func (f ErringFinder) Resolve(context.Context, string) (redirect.Lookup, error) {
	return redirect.Lookup{}, f.TheErr
}

// FakeCache is a hand-written in-memory redirect.Cache that records lookups and injects failures.
type FakeCache struct {
	mu    sync.Mutex
	store map[string]redirect.Lookup
	// Lookups is the lookup log, in order.
	Lookups []string
	// GetErr is the canned failure returned by Get (nil = healthy).
	GetErr error
	// PutErr is the canned failure returned by Put (nil = healthy).
	PutErr error
	// Degraded reports whether a canned failure has been hit.
	Degraded bool
}

func NewFakeCache() *FakeCache { return &FakeCache{store: map[string]redirect.Lookup{}} }

func (c *FakeCache) Get(_ context.Context, code string) (redirect.Lookup, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Lookups = append(c.Lookups, code)
	if c.GetErr != nil {
		err := c.GetErr
		c.Degraded = true
		return redirect.Lookup{}, false, err
	}
	lookup, ok := c.store[code]
	return lookup, ok, nil
}

func (c *FakeCache) Put(_ context.Context, code string, lookup redirect.Lookup) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.PutErr != nil {
		c.Degraded = true
		return c.PutErr
	}
	c.store[code] = lookup
	return nil
}

// Prime seeds the cache as if an entry already lived there (never-expiring link).
func (c *FakeCache) Prime(code, longURL string) {
	c.PrimeEntry(code, Entry{LongURL: longURL})
}

// Entry is the kit's mirror of redirect.Lookup for seeding assertions.
type Entry = redirect.Lookup

// PrimeEntry seeds the cache with a full lookup (expiry included).
func (c *FakeCache) PrimeEntry(code string, entry Entry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store[code] = entry
}

// EntryOf returns the stored entry for code, when present.
func (c *FakeCache) EntryOf(code string) (Entry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.store[code]
	return e, ok
}

// ErrOnlyErr is a generic infrastructure error with no declared intent.
var ErrOnlyErr = errors.New("connection reset by unknown failure")
