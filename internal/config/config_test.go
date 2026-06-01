package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	// Clear all env vars that could affect config.
	for _, key := range []string{
		"VAULTGATE_PORT",
		"VAULTGATE_READ_TIMEOUT",
		"VAULTGATE_WRITE_TIMEOUT",
		"VAULTGATE_IDLE_TIMEOUT",
		"VAULTGATE_SHUTDOWN_TIMEOUT",
		"VAULTGATE_DOWNSTREAM_URL",
		"VAULTGATE_ROUTES_FILE",
		"VAULTGATE_JWT_SECRET",
		"VAULTGATE_RATE_LIMIT_RPS",
		"VAULTGATE_RATE_LIMIT_BURST",
	} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != 8080 {
		t.Errorf("Port = %d, want 8080", cfg.Port)
	}
	if cfg.ReadTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %v, want 10s", cfg.ReadTimeout)
	}
	if cfg.WriteTimeout != 15*time.Second {
		t.Errorf("WriteTimeout = %v, want 15s", cfg.WriteTimeout)
	}
	if cfg.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %v, want 60s", cfg.IdleTimeout)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 10s", cfg.ShutdownTimeout)
	}
	if len(cfg.Routes) != 1 {
		t.Fatalf("Routes length = %d, want 1", len(cfg.Routes))
	}
	if cfg.Routes[0].Prefix != "/" {
		t.Errorf("Routes[0].Prefix = %q, want /", cfg.Routes[0].Prefix)
	}
	if cfg.Routes[0].Target.String() != "http://localhost:9090" {
		t.Errorf("Routes[0].Target = %q, want http://localhost:9090", cfg.Routes[0].Target.String())
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("VAULTGATE_PORT", "3000")
	t.Setenv("VAULTGATE_READ_TIMEOUT", "5s")
	t.Setenv("VAULTGATE_DOWNSTREAM_URL", "http://backend:8000")
	t.Setenv("VAULTGATE_JWT_SECRET", "my-secret")
	t.Setenv("VAULTGATE_RATE_LIMIT_RPS", "50")
	t.Setenv("VAULTGATE_RATE_LIMIT_BURST", "100")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != 3000 {
		t.Errorf("Port = %d, want 3000", cfg.Port)
	}
	if cfg.ReadTimeout != 5*time.Second {
		t.Errorf("ReadTimeout = %v, want 5s", cfg.ReadTimeout)
	}
	if cfg.JWTSecret != "my-secret" {
		t.Errorf("JWTSecret = %q, want my-secret", cfg.JWTSecret)
	}
	if cfg.RateLimitRPS != 50 {
		t.Errorf("RateLimitRPS = %f, want 50", cfg.RateLimitRPS)
	}
	if cfg.RateLimitBurst != 100 {
		t.Errorf("RateLimitBurst = %d, want 100", cfg.RateLimitBurst)
	}
	if cfg.Routes[0].Target.String() != "http://backend:8000" {
		t.Errorf("Routes[0].Target = %q, want http://backend:8000", cfg.Routes[0].Target.String())
	}
}

func TestLoadRoutesFile(t *testing.T) {
	content := `routes:
  - prefix: "/api/users"
    target: "http://users:8001"
  - prefix: "/api/orders"
    target: "http://orders:8002"
`
	dir := t.TempDir()
	path := filepath.Join(dir, "routes.yaml")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("VAULTGATE_ROUTES_FILE", path)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if len(cfg.Routes) != 2 {
		t.Fatalf("Routes length = %d, want 2", len(cfg.Routes))
	}
	if cfg.Routes[0].Prefix != "/api/users" {
		t.Errorf("Routes[0].Prefix = %q, want /api/users", cfg.Routes[0].Prefix)
	}
	if cfg.Routes[0].Target.String() != "http://users:8001" {
		t.Errorf("Routes[0].Target = %q, want http://users:8001", cfg.Routes[0].Target.String())
	}
	if cfg.Routes[1].Prefix != "/api/orders" {
		t.Errorf("Routes[1].Prefix = %q, want /api/orders", cfg.Routes[1].Prefix)
	}
}

func TestLoadRoutesFileInvalid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(path, []byte("not: valid: yaml: ["), 0644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("VAULTGATE_ROUTES_FILE", path)

	_, err := Load()
	if err == nil {
		t.Error("Load() should return error for invalid YAML")
	}
}

func TestLoadRoutesFileNotFound(t *testing.T) {
	t.Setenv("VAULTGATE_ROUTES_FILE", "/nonexistent/routes.yaml")

	_, err := Load()
	if err == nil {
		t.Error("Load() should return error for missing routes file")
	}
}

func TestEnvIntInvalid(t *testing.T) {
	t.Setenv("VAULTGATE_PORT", "not-a-number")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	// Should fall back to default.
	if cfg.Port != 8080 {
		t.Errorf("Port = %d, want 8080 (fallback)", cfg.Port)
	}
}

func TestEnvDurationInvalid(t *testing.T) {
	t.Setenv("VAULTGATE_READ_TIMEOUT", "not-a-duration")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.ReadTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %v, want 10s (fallback)", cfg.ReadTimeout)
	}
}
