package kit

import (
	"context"
	"testing"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api"
	cachecfg "urlshortener/internal/drivers/cache"
	"urlshortener/internal/drivers/postgres"
	"urlshortener/internal/redirect"
	redirectapi "urlshortener/internal/redirect/api"
	redirectdata "urlshortener/internal/redirect/data"
	"urlshortener/internal/shorten"
	shortenapi "urlshortener/internal/shorten/api"
	shortendata "urlshortener/internal/shorten/data"
)

// ComposeReal builds the entire production stack over the shared
// testcontainer Postgres: the composition root's exact wiring, for e2e
// pillar tests. It runs the driver's embedded migrations and closes the
// pool at test end.
func ComposeReal(t *testing.T, databaseURL, baseURL string) *gin.Engine {
	t.Helper()

	pool, err := postgres.Connect(context.Background(), databaseURL)
	if err != nil {
		t.Skipf("could not connect to test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	mctx, cancel := context.WithTimeout(context.Background(), migrateBudget)
	defer cancel()
	if err := postgres.RunMigrations(mctx, pool); err != nil {
		t.Fatalf("migrations on test postgres: %v", err)
	}

	repo := shortendata.NewPostgresRepository(pool) // also implements CodeGenerator
	cache := cachecfg.NewMemory(0, 0)               // defensive defaults
	finder := redirectdata.NewPostgresFinder(pool)

	shortenUC := shorten.NewUseCase(repo, repo)
	redirectUC := redirect.NewUseCase(finder, cache)
	router := api.NewRouter(nil)
	api.MountShorten(router, shortenapi.NewHandler(shortenUC, baseURL))
	api.MountRedirect(router, redirectapi.NewHandler(redirectUC))
	return router
}
