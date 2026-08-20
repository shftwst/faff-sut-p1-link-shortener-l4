package config

import (
	"strings"
	"testing"
	"time"
)

func setEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestLoadFailsFastOnMissingRuntimeDSN(t *testing.T) {
	setEnv(t, map[string]string{
		"MIGRATION_DATABASE_URL": "postgres://migrator:pw@datastore:5432/linkshortener",
		"RUNTIME_DATABASE_URL":   "",
	})
	_, err := Load()
	if err == nil {
		t.Fatal("expected error on missing RUNTIME_DATABASE_URL, got nil")
	}
	if !strings.Contains(err.Error(), "RUNTIME_DATABASE_URL") {
		t.Fatalf("error should name the missing variable, got: %v", err)
	}
}

func TestLoadFailsFastOnMissingMigrationDSN(t *testing.T) {
	setEnv(t, map[string]string{
		"MIGRATION_DATABASE_URL": "",
		"RUNTIME_DATABASE_URL":   "postgres://app:pw@datastore:5432/linkshortener",
	})
	_, err := Load()
	if err == nil {
		t.Fatal("expected error on missing MIGRATION_DATABASE_URL, got nil")
	}
	if !strings.Contains(err.Error(), "MIGRATION_DATABASE_URL") {
		t.Fatalf("error should name the missing variable, got: %v", err)
	}
}

func TestLoadDefaultsAndValues(t *testing.T) {
	setEnv(t, map[string]string{
		"MIGRATION_DATABASE_URL": "postgres://migrator:pw@datastore:5432/linkshortener",
		"RUNTIME_DATABASE_URL":   "postgres://app:pw@datastore:5432/linkshortener",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ListenAddr != ":8080" {
		t.Fatalf("ListenAddr = %q, want :8080", cfg.ListenAddr)
	}
	if cfg.StartupRetryWindow != 30*time.Second {
		t.Fatalf("StartupRetryWindow = %v, want 30s", cfg.StartupRetryWindow)
	}
	if cfg.StartupRetryInterval != 1*time.Second {
		t.Fatalf("StartupRetryInterval = %v, want 1s", cfg.StartupRetryInterval)
	}
}

func TestLoadHonoursApiPort(t *testing.T) {
	setEnv(t, map[string]string{
		"API_PORT":               "9090",
		"MIGRATION_DATABASE_URL": "postgres://migrator:pw@datastore:5432/linkshortener",
		"RUNTIME_DATABASE_URL":   "postgres://app:pw@datastore:5432/linkshortener",
	})
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ListenAddr != ":9090" {
		t.Fatalf("ListenAddr = %q, want :9090", cfg.ListenAddr)
	}
}

func TestLoadRejectsInvalidRetryWindow(t *testing.T) {
	setEnv(t, map[string]string{
		"MIGRATION_DATABASE_URL":       "postgres://migrator:pw@datastore:5432/linkshortener",
		"RUNTIME_DATABASE_URL":         "postgres://app:pw@datastore:5432/linkshortener",
		"STARTUP_RETRY_WINDOW_SECONDS": "not-a-number",
	})
	if _, err := Load(); err == nil {
		t.Fatal("expected error on non-numeric STARTUP_RETRY_WINDOW_SECONDS, got nil")
	}
}
