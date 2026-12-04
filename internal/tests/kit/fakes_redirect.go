package kit

import (
	"context"
	"errors"
	"sync"

	"urlshortener/internal/redirect"
)

// RecordingFinder is a hand-written redirect.Finder: it records lookups
// (knowing whether the read path touched the source of truth is how the
// cache-first behavior is pinned) and resolves codes against a canned
// table.
type RecordingFinder struct {
	solved  map[string]string // canned resolutions
	Lookups []string          // lookup log, in order
}

func (f *RecordingFinder) Resolve(_ context.Context, code string) (string, error) {
	f.Lookups = append(f.Lookups, code)
	target, ok := f.solved[code]
	if !ok {
		return "", redirect.NotFound
	}
	return target, nil
}

// Solved is the fluent construction helper for the fake's table.
func (f *RecordingFinder) Solved(code, target string) *RecordingFinder {
	if f.solved == nil {
		f.solved = map[string]string{}
	}
	f.solved[code] = target
	return f
}

// NotFoundErr exposes the canned not-found failure for error injections.
var NotFoundErr = redirect.NotFound

// ErringFinder always fails with the given error: for degrade-path pins.
type ErringFinder struct{ TheErr error }

func (f ErringFinder) Resolve(context.Context, string) (string, error) {
	return "", f.TheErr
}

// FakeCache is a hand-written in-memory redirect.Cache: records whether
// the read path used it, and can inject Get/Put failures.
type FakeCache struct {
	mu       sync.Mutex
	store    map[string]string
	Lookups  []string
	GetErr   error // canned failure returned by Get (nil = healthy)
	PutErr   error // canned failure returned by Put (nil = healthy)
	Degraded bool
}

func NewFakeCache() *FakeCache { return &FakeCache{store: map[string]string{}} }

func (c *FakeCache) Get(_ context.Context, code string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Lookups = append(c.Lookups, code)
	if c.GetErr != nil {
		err := c.GetErr
		c.Degraded = true
		return "", false, err
	}
	target, ok := c.store[code]
	return target, ok, nil
}

func (c *FakeCache) Put(_ context.Context, code, longURL string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.PutErr != nil {
		c.Degraded = true
		return c.PutErr
	}
	c.store[code] = longURL
	return nil
}

// Prime seeds the cache as if an entry already lived there.
func (c *FakeCache) Prime(code, longURL string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.store[code] = longURL
}

// ErrorsOnlyErr is a generic infrastructure error of no declared intent:
// everything unknown must map to the generic internal treatment.
var ErrOnlyErr = errors.New("connection reset by unknown failure")
