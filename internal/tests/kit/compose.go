package kit

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api"
	"urlshortener/internal/api/middleware"
	cachecfg "urlshortener/internal/drivers/cache"
	"urlshortener/internal/drivers/codegen"
	"urlshortener/internal/drivers/postgres"
	"urlshortener/internal/redirect"
	redirectapi "urlshortener/internal/redirect/api"
	redirectdata "urlshortener/internal/redirect/data"
	"urlshortener/internal/shorten"
	shortenapi "urlshortener/internal/shorten/api"
	shortendata "urlshortener/internal/shorten/data"
)

// ComposeReal wires the production stack over the shared testcontainer Postgres.
func ComposeReal(t *testing.T, databaseURL, baseURL string) *gin.Engine {
	t.Helper()

	pool, err := postgres.Connect(databaseURL, postgres.Options{
		ConnectTimeout: 5 * time.Second,
		MigrateTimeout: migrateBudget,
	})
	if err != nil {
		t.Skipf("could not connect to test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	repo := shortendata.NewPostgresRepository(pool)
	cache := cachecfg.NewMemory(0, 0)
	finder := redirectdata.NewPostgresFinder(pool)

	gen, err := codegen.NewRandomCodeGenerator(7)
	if err != nil {
		t.Fatalf("codegen: %v", err)
	}
	shortenUC := shorten.NewUseCase(repo, gen)
	redirectUC := redirect.NewUseCase(finder, cache)
	router := api.NewRouter(nil, nil)
	api.MountShorten(router, shortenapi.NewHandler(shortenUC, baseURL),
		middleware.BearerAuth(nil), middleware.RateLimit(0))
	api.MountRedirect(router, redirectapi.NewHandler(redirectUC))
	return router
}
