// Command api is the composition root and entry point of the process
// (standard v11: the root lives in cmd/<bin>/main.go; extra wiring goes to
// internal/app only when a second binary needs it). It owns every
// construction and wiring step — logger, configuration, database pool,
// migrations, adapter + use case composition, router assembly, server
// lifecycle and graceful shutdown (S14). It contains no business logic.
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
	// Logging is the process's FIRST tool (ADR-003): the JSON logger is
	// built and installed as slog default BEFORE anything can fail, so
	// config errors and fatal lines are already structured. The level
	// starts at INFO; run() lowers it to WARN in prod right after the
	// environment is known.
	logger := newLogger()

	if err := run(logger); err != nil {
		slog.Error("api: fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

// run bootstraps the whole application and blocks until the server stops.
// It takes no context parameter: the process owns its own lifetime — it
// listens for SIGINT/SIGTERM itself and shuts the server down gracefully,
// and the 5s database connect budget creates its own deadline context
// below. Callers only need the terminal outcome (error or nil).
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

// applyEnv derives the framework-facing defaults of the environment
// (standard v11 rule: differences BETWEEN environments are exactly these
// derived knobs; any further env-specific behavior declares its own env
// var in config instead of branching on Env).
func applyEnv(logger *slog.Logger, env config.Environment) {
	switch env {
	case config.EnvDev:
		gin.SetMode(gin.DebugMode)
	case config.EnvProd:
		gin.SetMode(gin.ReleaseMode)
		config.SetWarnLevel()
	}
}

// newLogger builds the structured JSON logger and installs it as the
// process default (S13, ADR-003). The level is a live LevelVar so prod
// can lower noise after the environment is known (config.SetWarnLevel).
// The handler is wrapped with config.Wrap (S30): any record logged with a
// request context carrying a request id gains a request_id attribute.
func newLogger() *slog.Logger {
	logger := slog.New(config.Wrap(slog.NewJSONHandler(os.Stdout, config.LogOptions())))
	slog.SetDefault(logger)
	return logger
}

// connectDatabase owns the DATABASE PHASE (S20): connect with a hard 5s
// budget (a database that takes longer is down for startup purposes —
// fail fast and let the supervisor restart), then migrations under their
// OWN deadline. Wrapping uses %w so callers can errors.Is/As through it.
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

// buildRouter composes the application: the ONE postgres adapter
// implements every slice-owned interface (shorten's Repository +
// CodeGenerator + redirect's Finder); they stay separate interface types
// so the slices never know the capabilities share a connection pool. The
// redirect cache is ONE cache.Memory built here from the config knobs —
// the composition root is the single place that decides WHICH cache
// engine backs the redirect slice's Cache interface.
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

// serve runs the HTTP server until SIGINT/SIGTERM or a listen error, and
// shuts down gracefully within a 10s budget.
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
