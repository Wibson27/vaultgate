// Package config loads gateway configuration from environment variables
// and an optional YAML routes file.
//
// Server settings (port, timeouts) come from env vars with sensible defaults.
// Route definitions come from a YAML file pointed to by VAULTGATE_ROUTES_FILE.
// If no routes file is provided, a single catch-all route forwards everything
// to VAULTGATE_DOWNSTREAM_URL (default http://localhost:9090).
package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds all gateway settings.
type Config struct {
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	JWTSecret       string  // HMAC-SHA256 signing key for JWT validation
	RateLimitRPS    float64 // sustained requests per second per client (0 = disabled)
	RateLimitBurst  int     // max burst size per client
	Routes          []Route
}

// Route maps a path prefix to a downstream service URL.
// When a request path starts with Prefix, the gateway forwards it to Target.
type Route struct {
	Prefix string   `yaml:"prefix"` // e.g. "/api/users"
	Target *url.URL // parsed from the YAML string field
}

// routeFile is the on-disk YAML structure.
type routeFile struct {
	Routes []routeEntry `yaml:"routes"`
}

type routeEntry struct {
	Prefix string `yaml:"prefix"`
	Target string `yaml:"target"`
}

// Load reads configuration from environment variables and an optional
// routes file. Returns an error if the routes file exists but cannot
// be parsed, or if any route target is not a valid URL.
func Load() (Config, error) {
	cfg := Config{
		Port:            envInt("VAULTGATE_PORT", 8080),
		ReadTimeout:     envDuration("VAULTGATE_READ_TIMEOUT", 10*time.Second),
		WriteTimeout:    envDuration("VAULTGATE_WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:     envDuration("VAULTGATE_IDLE_TIMEOUT", 60*time.Second),
		ShutdownTimeout: envDuration("VAULTGATE_SHUTDOWN_TIMEOUT", 10*time.Second),
		JWTSecret:       os.Getenv("VAULTGATE_JWT_SECRET"),
		RateLimitRPS:    envFloat("VAULTGATE_RATE_LIMIT_RPS", 10),
		RateLimitBurst:  envInt("VAULTGATE_RATE_LIMIT_BURST", 20),
	}

	routesPath := os.Getenv("VAULTGATE_ROUTES_FILE")
	if routesPath != "" {
		routes, err := loadRoutesFile(routesPath)
		if err != nil {
			return Config{}, fmt.Errorf("loading routes file %s: %w", routesPath, err)
		}
		cfg.Routes = routes
	} else {
		// No routes file — single catch-all downstream from env var.
		target := envURL("VAULTGATE_DOWNSTREAM_URL", "http://localhost:9090")
		cfg.Routes = []Route{
			{Prefix: "/", Target: target},
		}
	}

	return cfg, nil
}

// loadRoutesFile reads and parses a YAML routes file.
func loadRoutesFile(path string) ([]Route, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading file: %w", err)
	}

	var rf routeFile
	if err := yaml.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("parsing yaml: %w", err)
	}

	if len(rf.Routes) == 0 {
		return nil, fmt.Errorf("no routes defined")
	}

	routes := make([]Route, 0, len(rf.Routes))
	for _, entry := range rf.Routes {
		if entry.Prefix == "" {
			return nil, fmt.Errorf("route missing prefix")
		}
		if entry.Target == "" {
			return nil, fmt.Errorf("route %q missing target", entry.Prefix)
		}
		u, err := url.Parse(entry.Target)
		if err != nil {
			return nil, fmt.Errorf("route %q: invalid target URL %q: %w", entry.Prefix, entry.Target, err)
		}
		routes = append(routes, Route{Prefix: entry.Prefix, Target: u})
	}

	return routes, nil
}

// envURL reads key from the environment and parses it as a *url.URL.
// Returns the parsed fallback if the key is unset or cannot be parsed.
func envURL(key, fallback string) *url.URL {
	v := os.Getenv(key)
	if v == "" {
		v = fallback
	}
	u, err := url.Parse(v)
	if err != nil {
		u, _ = url.Parse(fallback)
	}
	return u
}

// envFloat reads key from the environment and parses it as a float64.
// Returns fallback if the key is unset or cannot be parsed.
func envFloat(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

// envInt reads key from the environment and parses it as an integer.
// Returns fallback if the key is unset or cannot be parsed.
func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// envDuration reads key from the environment and parses it as a
// time.Duration (e.g. "5s", "500ms", "2m"). Returns fallback if
// the key is unset or cannot be parsed.
func envDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
