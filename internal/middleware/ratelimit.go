package middleware

import (
	"log/slog"
	"net"
	"net/http"

	"github.com/Wibson27/vaultgate/internal/ratelimit"
)

// RateLimit returns a middleware that enforces per-client request rate
// limits. Requests that exceed the limit receive 429 Too Many Requests.
//
// Client identification: uses the IP address from r.RemoteAddr, with
// X-Forwarded-For support for requests behind a load balancer. In
// production behind a trusted proxy, the real client IP is in XFF.
func RateLimit(limiter ratelimit.Limiter) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := clientIP(r)

			if !limiter.Allow(key) {
				slog.Warn("rate limited",
					"client_ip", key,
					"method", r.Method,
					"path", r.URL.Path,
					"request_id", GetRequestID(r.Context()),
				)

				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error":"rate_limit_exceeded"}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// clientIP extracts the client IP address from the request.
//
// Priority:
// 1. X-Forwarded-For header (first IP = original client)
// 2. X-Real-IP header (set by some proxies)
// 3. r.RemoteAddr (direct connection)
//
// net.SplitHostPort strips the port from RemoteAddr. RemoteAddr is
// "ip:port" for IPv4 or "[ip]:port" for IPv6. SplitHostPort handles both.
func clientIP(r *http.Request) string {
	// Check X-Forwarded-For first (most common in production).
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// XFF can contain multiple IPs: "client, proxy1, proxy2".
		// The first one is the original client.
		for i := 0; i < len(xff); i++ {
			if xff[i] == ',' {
				return xff[:i]
			}
		}
		return xff
	}

	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Fall back to direct connection address.
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
