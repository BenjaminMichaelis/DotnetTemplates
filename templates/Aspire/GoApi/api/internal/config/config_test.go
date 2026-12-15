package config_test

import (
	"testing"
	"time"

	"example.com/goapi/internal/config"
)

func TestLoadAppliesDefaults(t *testing.T) {
	// Clear settings the machine running the tests might have set.
	for _, name := range []string{"HOST", "PORT", "HEALTH_PORT", "MIGRATE_ON_STARTUP", "API_REFERENCE", "SHUTDOWN_TIMEOUT"} {
		t.Setenv(name, "")
	}
	t.Setenv("DATABASE_URL", "postgres://localhost/app")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	want := config.Config{
		Host:            "localhost",
		Port:            8080,
		DatabaseURL:     "postgres://localhost/app",
		ShutdownTimeout: 10 * time.Second,
	}
	if cfg != want {
		t.Fatalf("Load() = %+v, want %+v", cfg, want)
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")

	if _, err := config.Load(); err == nil {
		t.Fatal("Load() succeeded without DATABASE_URL, want an error")
	}
}

func TestLoadReadsAPIReference(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/app")
	t.Setenv("API_REFERENCE", "true")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !cfg.APIReference {
		t.Fatal("APIReference = false with API_REFERENCE=true, want true")
	}
}
