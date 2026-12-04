// Command api is the process entry point and composition root of the API server.
package main

import (
	"context"
	"errors"
	"fmt"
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
	"urlshortener/internal/config"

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

	pool, err := connectDatabase(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	router := buildRouter(logger, pool, cfg.BaseURL, cfg.CacheTTL, cfg.CacheMaxEntries)
	return serve(logger, router, cfg.Port)
}

func applyEnv(logger *slog.Logger, env config.Environment) {
	switch env {
	case config.EnvDev:
		gin.SetMode(gin.DebugMode)
	case config.EnvProd:
		gin.SetMode(gin.ReleaseMode)
		config.SetWarnLevel()
	}
}

func newLogger() *slog.Logger {
	logger := slog.New(config.Wrap(slog.NewJSONHandler(os.Stdout, config.LogOptions())))
	slog.SetDefault(logger)
	return logger
}

func connectDatabase(databaseURL string) (*pgxpool.Pool, error) {
	connectCtx, cancelConnect := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelConnect()
	pool, err := postgres.Connect(connectCtx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("api: could not connect to database: %w", err)
	}

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelMigrate()
	if err := postgres.RunMigrations(migrateCtx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("api: could not run migrations: %w", err)
	}
	return pool, nil
}

func buildRouter(logger *slog.Logger, pool *pgxpool.Pool, baseURL string, cacheTTL time.Duration, cacheMaxEntries int) http.Handler {
	shortenRepo := shortendata.NewPostgresRepository(pool)
	cacheAdapter := cachecfg.NewMemory(cacheTTL, cacheMaxEntries)
	shortenUseCase := shorten.NewUseCase(shortenRepo, shortenRepo)
	redirectRepo := redirectdata.NewPostgresFinder(pool)
	redirectUseCase := redirect.NewUseCase(redirectRepo, cacheAdapter)

	router := api.NewRouter(logger)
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
