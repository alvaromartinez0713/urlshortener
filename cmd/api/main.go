// Command api is the process entry point and composition root of the API server.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	cachecfg "urlshortener/internal/drivers/cache"
	"urlshortener/internal/drivers/postgres"
	redisdriver "urlshortener/internal/drivers/redis"

	"urlshortener/internal/api"
	"urlshortener/internal/api/middleware"
	"urlshortener/internal/api/requestctx"
	"urlshortener/internal/config"
	"urlshortener/internal/drivers/codegen"
	"urlshortener/internal/drivers/observability"

	"urlshortener/internal/redirect"
	redirectapi "urlshortener/internal/redirect/api"
	redirectdata "urlshortener/internal/redirect/data"

	"urlshortener/internal/shorten"
	shortenapi "urlshortener/internal/shorten/api"
	shortendata "urlshortener/internal/shorten/data"
)

// defaultCodeLength is the production short-code length (7 base62 chars ≈
// 3.5e12 possibilities); at ~1000 writes/s a birthday collision arrives about
// every 8 days and costs one bounded retry.
const defaultCodeLength = 7

func main() {
	logger := newLogger()

	if err := run(logger); err != nil {
		slog.Error("api: fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	applyEnv(logger, cfg.Env)

	pool, err := postgres.Connect(cfg.DatabaseURL, postgres.Options{
		ConnectTimeout: cfg.ConnectTimeout,
		MigrateTimeout: cfg.MigrateTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	router, err := buildRouter(logger, pool, cfg)
	if err != nil {
		return err
	}
	return serve(logger, router, cfg.Port)
}

func applyEnv(_ *slog.Logger, env config.Environment) {
	switch env {
	case config.EnvDev:
		gin.SetMode(gin.DebugMode)
	case config.EnvProd:
		gin.SetMode(gin.ReleaseMode)
	}
}

func newLogger() *slog.Logger {
	logger := slog.New(requestctx.WrapLogHandler(slog.NewJSONHandler(os.Stdout, nil)))
	slog.SetDefault(logger)
	return logger
}

func buildRouter(logger *slog.Logger, pool *pgxpool.Pool, cfg config.Config) (http.Handler, error) {
	shortenRepo := shortendata.NewPostgresRepository(pool)
	gen, err := codegen.NewRandomCodeGenerator(defaultCodeLength)
	if err != nil {
		return nil, err
	}
	shortenUseCase := shorten.NewUseCase(shortenRepo, gen)
	redirectRepo := redirectdata.NewPostgresFinder(pool)
	cacheAdapter, err := newCacheEngine(context.Background(), cfg, cfg.CacheTTL, cfg.CacheMaxEntries)
	if err != nil {
		return nil, err
	}
	redirectUseCase := redirect.NewUseCase(redirectRepo, cacheAdapter).
		WithMeter(observability.RedirectMeter{})

	router := api.NewRouter(logger, observability.RequestRecorder{})
	api.MountReadiness(router, pool)
	api.MountMetrics(router, observability.Handler())
	api.MountShorten(router, shortenapi.NewHandler(shortenUseCase, cfg.BaseURL),
		middleware.BearerAuth(cfg.APIKeys), middleware.RateLimit(cfg.RateLimitRPM))
	api.MountRedirect(router, redirectapi.NewHandler(redirectUseCase))
	return router,
		nil
}

// newCacheEngine selects the cache backing the redirect read path:
// Redis when REDIS_ADDR is set (shared across replicas), else the in-process
// engine. A configured but unreachable Redis fails startup (fail fast),
// because silent degradation already covers runtime outages.
func newCacheEngine(ctx context.Context, cfg config.Config, ttl time.Duration, maxEntries int) (redirect.Cache, error) {
	if cfg.RedisAddr == "" {
		return cachecfg.NewMemory(ttl, maxEntries), nil
	}
	engine, err := redisdriver.New(ctx, cfg.RedisAddr, cfg.RedisPassword, ttl, maxEntries)
	if err != nil {
		return nil, err
	}
	slog.Info("cache using shared redis", slog.String("addr", cfg.RedisAddr))
	return engine, nil
}

func serve(logger *slog.Logger, handler http.Handler, port string) error {
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case <-stop:
	}

	logger.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}
