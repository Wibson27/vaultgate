package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
)

// Recovery catches panics from downstream handlers and converts them
// to 500 Internal Server Error responses. Without this, a panic in
// any handler goroutine would crash the entire gateway process.
//
// net/http's default Server already recovers panics per-connection,
// but it logs to the default logger (not slog) and aborts the
// connection without sending a proper HTTP response. This middleware
// gives us structured logging, a clean JSON error body, and the
// request ID for correlation.
//
// The recover() builtin only works in the same goroutine where the
// panic occurred. Since net/http calls each handler on the
// connection's goroutine (the one running the accept loop dispatched
// to), and our middleware wraps that handler, recover() here catches
// panics from the entire handler chain below us.
func Recovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				// debug.Stack() returns the goroutine's stack trace as
				// a byte slice. This is the same output you'd see if
				// the panic were unrecovered — function names, file
				// paths, line numbers.
				stack := debug.Stack()

				slog.Error("panic recovered",
					"error", err,
					"method", r.Method,
					"path", r.URL.Path,
					"request_id", GetRequestID(r.Context()),
					"stack", string(stack),
				)

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusInternalServerError)
				w.Write([]byte(`{"error":"internal_server_error"}`))
			}
		}()

		next.ServeHTTP(w, r)
	})
}
