// Package tests holds the shared test infrastructure of the pillar-based
// suite (standard v11 S12): composing the whole application through the
// same constructors the composition root uses, backed either by fakes
// (acceptance) or real clients (e2e). Test-only: no production package
// imports this directory.
package kit

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api"
	"urlshortener/internal/errors"
	"urlshortener/internal/redirect"
	redirectapi "urlshortener/internal/redirect/api"
	"urlshortener/internal/shorten"
	shortenapi "urlshortener/internal/shorten/api"
)

// Compose builds the full HTTP stack of the process over arbitrary
// persistence implementations: the same wiring the composition root runs.
// It returns the mounted engine ready for httptest.
func Compose(t *testing.T, repo shorten.Repository, gen shorten.CodeGenerator, finder redirect.Finder, cache redirect.Cache, baseURL string) *gin.Engine {
	t.Helper()

	shortenUC := shorten.NewUseCase(repo, gen)
	redirectUC := redirect.NewUseCase(finder, cache)
	router := api.NewRouter(nil)
	api.MountShorten(router, shortenapi.NewHandler(shortenUC, baseURL))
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

// FakeRepository is a hand-written in-memory shorten.Repository: records
// saves and can inject failures.
type FakeRepository struct {
	Saved    []shorten.ShortURL
	SaveErrs []error // optional canned errors, consumed in Save order (nil = success)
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

// FakeCodeGenerator hands out canned sequence values: recording and
// deterministic, for retry assertions.
type FakeCodeGenerator struct {
	Seqs  []uint64
	calls int
}

func (f *FakeCodeGenerator) NextSequence() (uint64, error) {
	defer func() { f.calls++ }()
	if f.calls >= len(f.Seqs) {
		return 0, errors.Declare(errors.Internal, "sequence exhausted in test")
	}
	return f.Seqs[f.calls], nil
}

// CallsSeen is the exported count of NextSequence invocations.
func (f *FakeCodeGenerator) CallsSeen() int { return f.calls }
