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

	"urlshortener/internal/api"
	"urlshortener/internal/api/requestctx"
	"urlshortener/internal/config"
	"urlshortener/internal/observability"

	"urlshortener/internal/redirect"
	redirectapi "urlshortener/internal/redirect/api"
	redirectdata "urlshortener/internal/redirect/data"

	"urlshortener/internal/shorten"
	shortenapi "urlshortener/internal/shorten/api"
	shortendata "urlshortener/internal/shorten/data"
)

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

	router := buildRouter(logger, pool, cfg.BaseURL, cfg.CacheTTL, cfg.CacheMaxEntries)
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

func buildRouter(logger *slog.Logger, pool *pgxpool.Pool, baseURL string, cacheTTL time.Duration, cacheMaxEntries int) http.Handler {
	shortenRepo := shortendata.NewPostgresRepository(pool)
	cacheAdapter := cachecfg.NewMemory(cacheTTL, cacheMaxEntries)
	shortenUseCase := shorten.NewUseCase(shortenRepo, shortenRepo)
	redirectRepo := redirectdata.NewPostgresFinder(pool)
	redirectUseCase := redirect.NewUseCase(redirectRepo, cacheAdapter).
		WithMeter(observability.RedirectMeter{})

	router := api.NewRouter(logger)
	api.MountReadiness(router, pool)
	api.MountMetrics(router)
	api.MountShorten(router, shortenapi.NewHandler(shortenUseCase, baseURL))
	api.MountRedirect(router, redirectapi.NewHandler(redirectUseCase))
	return router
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
