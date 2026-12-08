// Package config is the single reader of the process's environment settings.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment names a deployment target.
type Environment string

// EnvDev and EnvProd are the supported deployment environments.
const (
	EnvDev  Environment = "dev"
	EnvProd Environment = "prod"
)

// Config holds the process-level settings read from the environment.
type Config struct {
	// Env is the deployment target from APP_ENV (dev or prod).
	Env Environment

	// Port is the TCP listen port from PORT (default 8080).
	Port string

	// DatabaseURL is the PostgreSQL connection string from DATABASE_URL.
	DatabaseURL string

	// BaseURL is the public origin of generated short URLs from BASE_URL.
	BaseURL string

	// CacheTTL is the redirect-cache expiry from CACHE_TTL (default 5m).
	CacheTTL time.Duration

	// CacheMaxEntries is the cap on distinct cached codes from CACHE_MAX_ENTRIES (default 10000).
	CacheMaxEntries int

	// ConnectTimeout bounds establishing the database pool from CONNECT_TIMEOUT (default 5s).
	ConnectTimeout time.Duration

	// MigrateTimeout bounds applying the embedded database migrations from MIGRATE_TIMEOUT (default 30s).
	MigrateTimeout time.Duration

	// RedisAddr is the Redis address (host:port) from REDIS_ADDR. Empty selects the in-process cache.
	RedisAddr string

	// RedisPassword is the optional Redis AUTH password from REDIS_PASSWORD.
	RedisPassword string

	// APIKeys are the accepted bearer keys from API_KEYS (comma-separated); empty disables the guard.
	APIKeys []string

	// RateLimitRPM is the per-key quota for POST /shorten from RATE_LIMIT_RPM (0 = unlimited).
	RateLimitRPM int
}

// Load reads configuration from the environment, returning an error for missing or malformed values.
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

	connectTimeout, err := time.ParseDuration(envOr("CONNECT_TIMEOUT", "5s"))
	if err != nil {
		return Config{}, fmt.Errorf("config: CONNECT_TIMEOUT is not a valid duration: %w", err)
	}
	if connectTimeout <= 0 {
		return Config{}, fmt.Errorf("config: CONNECT_TIMEOUT %q must be positive", connectTimeout)
	}
	migrateTimeout, err := time.ParseDuration(envOr("MIGRATE_TIMEOUT", "30s"))
	if err != nil {
		return Config{}, fmt.Errorf("config: MIGRATE_TIMEOUT is not a valid duration: %w", err)
	}
	if migrateTimeout <= 0 {
		return Config{}, fmt.Errorf("config: MIGRATE_TIMEOUT %q must be positive", migrateTimeout)
	}
	cfg.ConnectTimeout = connectTimeout
	cfg.MigrateTimeout = migrateTimeout

	cfg.RedisAddr = os.Getenv("REDIS_ADDR")
	cfg.RedisPassword = os.Getenv("REDIS_PASSWORD")

	cfg.APIKeys = parseKeys(os.Getenv("API_KEYS"))
	rpm, err := strconv.Atoi(envOr("RATE_LIMIT_RPM", "0"))
	if err != nil {
		return Config{}, fmt.Errorf("config: RATE_LIMIT_RPM is not a number")
	}
	if rpm < 0 {
		return Config{}, fmt.Errorf("config: RATE_LIMIT_RPM %d must not be negative", rpm)
	}
	cfg.RateLimitRPM = rpm

	return cfg, nil
}

// parseKeys splits a comma-separated allowlist, dropping empty entries.
func parseKeys(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	keys := make([]string, 0, len(parts))
	for _, p := range parts {
		if k := strings.TrimSpace(p); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}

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

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
