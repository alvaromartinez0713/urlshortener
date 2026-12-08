// Package kit holds the shared test infrastructure of the suite: composition and fakes.
package kit

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api"
	"urlshortener/internal/api/middleware"
	"urlshortener/internal/errors"
	"urlshortener/internal/redirect"
	redirectapi "urlshortener/internal/redirect/api"
	"urlshortener/internal/shorten"
	shortenapi "urlshortener/internal/shorten/api"
	"urlshortener/internal/shorten/valueobjects"
)

// Compose wires the full HTTP stack over arbitrary persistence implementations.
func Compose(t *testing.T, repo shorten.Repository, gen shorten.CodeGenerator, finder redirect.Finder, cache redirect.Cache, baseURL string) *gin.Engine {
	return ComposeSecured(t, repo, gen, finder, cache, baseURL, nil, 0)
}

// ComposeSecured wires the stack with the S7 guards: a bearer allowlist and a per-key RPM quota.
func ComposeSecured(t *testing.T, repo shorten.Repository, gen shorten.CodeGenerator, finder redirect.Finder, cache redirect.Cache, baseURL string, apiKeys []string, rpm int) *gin.Engine {
	t.Helper()

	shortenUC := shorten.NewUseCase(repo, gen)
	redirectUC := redirect.NewUseCase(finder, cache)
	router := api.NewRouter(nil, nil)
	api.MountShorten(router, shortenapi.NewHandler(shortenUC, baseURL),
		middleware.BearerAuth(apiKeys), middleware.RateLimit(rpm))
	api.MountRedirect(router, redirectapi.NewHandler(redirectUC))
	return router
}

// NewServer serves router over an httptest server, closing on test end.
func NewServer(t *testing.T, router *gin.Engine) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	return srv
}

// FakeRepository is a hand-written in-memory shorten.Repository: it records saves and can inject failures.
type FakeRepository struct {
	Saved []shorten.ShortURL
	// SaveErrs are optional canned errors consumed in Save order (nil = success).
	SaveErrs []error
}

func (f *FakeRepository) Save(_ context.Context, su shorten.ShortURL) error {
	if len(f.SaveErrs) > 0 {
		err := f.SaveErrs[0]
		f.SaveErrs = f.SaveErrs[1:]
		if err != nil {
			return err
		}
	}
	f.Saved = append(f.Saved, su)
	return nil
}

// FindExisting scans the recorded saves for a matching canonical target.
func (f *FakeRepository) FindExisting(_ context.Context, canonicalTarget string) (shorten.ShortURL, bool, error) {
	for _, su := range f.Saved {
		if target, err := valueobjects.NewLongURL(su.Target()); err == nil && target.Canonical() == canonicalTarget {
			return su, true, nil
		}
	}
	return shorten.ShortURL{}, false, nil
}

// FakeCodeGenerator hands out canned random codes.
type FakeCodeGenerator struct {
	Codes []string
	calls int
}

func (f *FakeCodeGenerator) NextCode(_ context.Context) (string, error) {
	defer func() { f.calls++ }()
	if f.calls >= len(f.Codes) {
		return "", errors.Declare(errors.Internal, "random codes exhausted in test")
	}
	return f.Codes[f.calls], nil
}

// CallsSeen is the exported count of NextCode invocations.
func (f *FakeCodeGenerator) CallsSeen() int { return f.calls }
