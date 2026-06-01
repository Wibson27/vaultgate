package middleware

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
)

// requestIDKey is an unexported type to prevent context key collisions.
// Two packages using the same string key would silently overwrite each
// other's values. Using a distinct type makes the key unique to this
// package — only code with access to this type can read the value.
type requestIDKey struct{}

// RequestID generates a unique ID for each request, stores it in the
// request context, and sets it as the X-Request-ID response header.
//
// If the incoming request already has an X-Request-ID header (set by
// an upstream load balancer or client), that value is preserved instead
// of generating a new one. This supports distributed tracing chains.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = generateID()
		}

		// Store in context so downstream handlers and middlewares can
		// retrieve it via GetRequestID without parsing headers.
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)

		// Set on the response so the caller can correlate their request
		// with gateway logs.
		w.Header().Set("X-Request-ID", id)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// GetRequestID extracts the request ID from a context. Returns empty
// string if no request ID was set (defensive — should never happen
// if RequestID middleware is in the chain).
func GetRequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// generateID returns a 16-character hex string (8 random bytes).
// crypto/rand reads from the OS entropy pool (/dev/urandom on Linux,
// CryptGenRandom on Windows). 8 bytes = 64 bits of entropy, which
// gives a collision probability of ~1 in 2^32 after 2^32 requests
// (birthday paradox). Sufficient for request tracing — UUIDs are
// 122 bits but the extra length adds no practical value here.
func generateID() string {
	b := make([]byte, 8)
	// crypto/rand.Read never returns an error on supported platforms.
	// If it does (entropy pool exhausted — effectively impossible on
	// modern OS), the zero bytes still produce a valid hex string.
	rand.Read(b)
	return hex.EncodeToString(b)
}
