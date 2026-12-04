// Package config is the process's single environment reader: every
// deployment setting enters through Load and flows down as plain values.
// No other package may call os.Getenv or re-implement env fallbacks.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Environment names a deployment target that framework-facing knobs (gin
// mode, log level) are derived from.
type Environment string

const (
	EnvDev  Environment = "dev"
	EnvProd Environment = "prod"
)

// Config holds the process-level settings Load reads from the environment.
// It is constructed only in the composition root.
type Config struct {
	// Env is the deployment target (APP_ENV, default dev, must be dev or
	// prod); garbage fails Load.
	Env Environment

	// Port is the TCP listen port (PORT, default 8080, must be 1-65535).
	Port string

	// DatabaseURL is the PostgreSQL connection string (DATABASE_URL,
	// required).
	DatabaseURL string

	// BaseURL is the public origin of generated short URLs (BASE_URL,
	// default "http://localhost:"+Port).
	BaseURL string

	// CacheTTL is the expiry of in-memory redirect-cache entries (CACHE_TTL,
	// a Go duration string, default 5m). Codes are immutable, so it bounds
	// memory, not consistency.
	CacheTTL time.Duration

	// CacheMaxEntries is the cap on distinct cached codes (CACHE_MAX_ENTRIES,
	// default 10000, positive).
	CacheMaxEntries int
}

// Load reads configuration from the environment. Missing or malformed
// required values are errors: the process refuses to start half-configured.
func Load() (Config, error) {
	env := Environment(envOr("APP_ENV", string(EnvDev)))
	if env != EnvDev && env != EnvProd {
		return Config{}, fmt.Errorf("config: APP_ENV %q must be one of: dev, prod", env)
	}

	port := envOr("PORT", "8080")
	if err := validatePort(port); err != nil {
		return Config{}, err
	}

	cfg := Config{
		Env:         env,
		Port:        port,
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	cfg.BaseURL = envOr("BASE_URL", "http://localhost:"+cfg.Port)
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL is required")
	}

	ttl, err := time.ParseDuration(envOr("CACHE_TTL", "5m"))
	if err != nil {
		return Config{}, fmt.Errorf("config: CACHE_TTL is not a valid duration: %w", err)
	}
	if ttl <= 0 {
		return Config{}, fmt.Errorf("config: CACHE_TTL %q must be positive", ttl)
	}
	maxEntries, err := strconv.Atoi(envOr("CACHE_MAX_ENTRIES", "10000"))
	if err != nil {
		return Config{}, fmt.Errorf("config: CACHE_MAX_ENTRIES is not a number")
	}
	if maxEntries <= 0 {
		return Config{}, fmt.Errorf("config: CACHE_MAX_ENTRIES %d must be positive", maxEntries)
	}
	cfg.CacheTTL = ttl
	cfg.CacheMaxEntries = maxEntries

	return cfg, nil
}

// validatePort accepts a decimal integer TCP port in [1, 65535]. Port 0 is
// rejected because an OS-assigned random port cannot match the configured
// BaseURL.
func validatePort(port string) error {
	n, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("config: PORT %q is not a number", port)
	}
	if n < 1 || n > 65535 {
		return fmt.Errorf("config: PORT %q is outside the valid range 1-65535", port)
	}
	return nil
}

// envOr returns the env value for key, or fallback when unset or empty.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
