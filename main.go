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

	"github.com/Wibson27/vaultgate/internal/config"
	"github.com/Wibson27/vaultgate/internal/middleware"
	"github.com/Wibson27/vaultgate/internal/proxy"
	"github.com/Wibson27/vaultgate/internal/ratelimit"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// Build the top-level mux. Health is owned by the gateway.
	// Everything else delegates to the proxy router.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	// Mount the proxy router. All routes from config are registered
	// under the proxy's internal ServeMux. The top-level "/" pattern
	// delegates to that mux, which does its own longest-prefix matching.
	proxyRouter := proxy.NewRouter(cfg.Routes)
	mux.Handle("/", proxyRouter)

	// Middleware chain wraps the entire mux (including health).
	// Execution order (outermost to innermost):
	//   Recovery → RequestID → Logging → Auth → mux
	//
	// Recovery must be outermost to catch panics from any layer.
	// RequestID runs before Logging so log entries include the ID.
	// Auth runs after Logging so rejected requests are still logged.
	// Auth skips /health — health checks must work without tokens.
	//
	// If no JWT secret is configured, auth is disabled entirely.
	// This lets the gateway run without auth in development.
	middlewares := []func(http.Handler) http.Handler{
		middleware.Recovery,
		middleware.RequestID,
		middleware.Logging,
	}

	// Rate limiting: applied before auth so brute-force token guessing
	// hits the rate limit before the JWT validation cost.
	if cfg.RateLimitRPS > 0 {
		limiter := ratelimit.NewInMemory(cfg.RateLimitRPS, cfg.RateLimitBurst, 5*time.Minute)
		defer limiter.Stop()
		middlewares = append(middlewares, middleware.RateLimit(limiter))
		slog.Info("rate limiting enabled",
			"rps", cfg.RateLimitRPS,
			"burst", cfg.RateLimitBurst,
		)
	}

	if cfg.JWTSecret != "" {
		middlewares = append(middlewares,
			middleware.Auth(cfg.JWTSecret, []string{"/health"}),
		)
		slog.Info("jwt auth enabled")
	} else {
		slog.Warn("jwt auth disabled: VAULTGATE_JWT_SECRET not set")
	}

	chain := middleware.Chain(middlewares...)
	handler := chain(mux)

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Port),
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	go func() {
		slog.Info("server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	<-ctx.Done()

	slog.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "error", err)
		os.Exit(1)
	}

	slog.Info("shutdown complete")
}
