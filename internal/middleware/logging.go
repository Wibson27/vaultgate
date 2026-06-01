package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

// statusRecorder wraps http.ResponseWriter to capture the status code.
//
// http.ResponseWriter doesn't expose the status code after WriteHeader
// is called — the value is written directly to the TCP connection's
// write buffer and not stored. We need it for logging, so this wrapper
// intercepts the WriteHeader call and saves the code.
//
// Memory layout (64-bit):
//
//	+----------------------------+
//	| ResponseWriter  (16 bytes) |  interface: (itab ptr, data ptr)
//	| statusCode      (8 bytes)  |  int, padded to 8 for alignment
//	| written         (1 byte)   |  bool
//	| (7 bytes padding)          |  alignment to 8-byte boundary
//	+----------------------------+
//	total: 32 bytes on heap
type statusRecorder struct {
	http.ResponseWriter
	statusCode int
	written    bool
}

func (sr *statusRecorder) WriteHeader(code int) {
	if !sr.written {
		sr.statusCode = code
		sr.written = true
	}
	sr.ResponseWriter.WriteHeader(code)
}

func (sr *statusRecorder) Write(b []byte) (int, error) {
	if !sr.written {
		// First Write without explicit WriteHeader implies 200 OK.
		// Match net/http behavior.
		sr.statusCode = http.StatusOK
		sr.written = true
	}
	return sr.ResponseWriter.Write(b)
}

// Logging logs every request with method, path, status code, duration,
// and request ID (if present in context from RequestID middleware).
//
// The log entry is emitted AFTER the response is written — this is
// post-processing. The duration measures wall-clock time from when the
// middleware received the request to when the inner handler returned,
// which includes downstream latency for proxied requests.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		sr := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(sr, r)

		duration := time.Since(start)

		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sr.statusCode,
			"duration_ms", duration.Milliseconds(),
			"request_id", GetRequestID(r.Context()),
		)
	})
}
