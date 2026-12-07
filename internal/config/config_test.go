package config

import (
	"strings"
	"testing"
	"time"
)

func baseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost:5432/test")
}

func TestLoadBudgetDefaults(t *testing.T) {
	baseEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ConnectTimeout != 5*time.Second {
		t.Errorf("ConnectTimeout = %v, want 5s default", cfg.ConnectTimeout)
	}
	if cfg.MigrateTimeout != 30*time.Second {
		t.Errorf("MigrateTimeout = %v, want 30s default", cfg.MigrateTimeout)
	}
}

func TestLoadBudgetOverrides(t *testing.T) {
	baseEnv(t)
	t.Setenv("CONNECT_TIMEOUT", "2s")
	t.Setenv("MIGRATE_TIMEOUT", "1m")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ConnectTimeout != 2*time.Second {
		t.Errorf("ConnectTimeout = %v, want 2s", cfg.ConnectTimeout)
	}
	if cfg.MigrateTimeout != time.Minute {
		t.Errorf("MigrateTimeout = %v, want 1m", cfg.MigrateTimeout)
	}
}

func TestLoadBudgetInvalidDuration(t *testing.T) {
	baseEnv(t)
	t.Setenv("CONNECT_TIMEOUT", "soon")

	_, err := Load()
	if err == nil {
		t.Fatal("Load: want error for CONNECT_TIMEOUT=soon")
	}
	if !strings.Contains(err.Error(), "CONNECT_TIMEOUT") {
		t.Errorf("error = %q, want it to name CONNECT_TIMEOUT", err)
	}
}

func TestLoadBudgetNonPositive(t *testing.T) {
	baseEnv(t)
	t.Setenv("MIGRATE_TIMEOUT", "0s")

	_, err := Load()
	if err == nil {
		t.Fatal("Load: want error for MIGRATE_TIMEOUT=0s")
	}
	if !strings.Contains(err.Error(), "MIGRATE_TIMEOUT") {
		t.Errorf("error = %q, want it to name MIGRATE_TIMEOUT", err)
	}
}
