// Package proxy provides a reverse proxy that routes requests to
// downstream backend services based on path prefix matching.
package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/Wibson27/vaultgate/internal/config"
)

// NewRouter returns an http.Handler that dispatches incoming requests
// to downstream services based on the configured route prefixes.
//
// Routes are registered on a ServeMux using Go 1.22+ pattern syntax.
// ServeMux handles longest-prefix matching: "/api/users/" beats "/"
// when the request path is "/api/users/123".
//
// Each route gets its own httputil.ReverseProxy instance with an
// independent connection pool to its downstream target.
func NewRouter(routes []config.Route) http.Handler {
	mux := http.NewServeMux()

	for _, route := range routes {
		// Capture loop variable for the closure.
		// Go 1.22+ makes this safe implicitly, but being explicit costs
		// nothing and makes intent clear.
		rp := newProxy(route.Target)
		pattern := route.Prefix

		// ServeMux requires trailing slash for subtree matching.
		// "/api/users" matches only "/api/users" exactly.
		// "/api/users/" matches "/api/users/", "/api/users/123", etc.
		// We want subtree matching, so ensure trailing slash — except
		// for "/" which is already a subtree catch-all.
		if pattern != "/" && pattern[len(pattern)-1] != '/' {
			// Register exact match first, then subtree.
			mux.Handle(pattern, rp)
			pattern += "/"
		}
		mux.Handle(pattern, rp)

		slog.Info("route registered",
			"prefix", route.Prefix,
			"target", route.Target.String(),
		)
	}

	return mux
}

// newProxy creates a reverse proxy for a single downstream target.
func newProxy(target *url.URL) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.SetXForwarded()
			r.Out.Host = r.In.Host
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Error("proxy error",
				"method", r.Method,
				"path", r.URL.Path,
				"target", target.String(),
				"error", err,
			)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			w.Write([]byte(`{"error":"bad_gateway"}`))
		},
	}
}
