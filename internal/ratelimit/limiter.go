// Package ratelimit provides per-client request rate limiting for the gateway.
//
// Two implementations exist behind the Limiter interface:
//   - InMemory: single-instance, zero dependencies, uses golang.org/x/time/rate
//   - (Redis: multi-instance, shared state — added when needed)
//
// The gateway identifies clients by IP address. Each unique IP gets its own
// token bucket. When the bucket is empty, the request is rejected with
// 429 Too Many Requests.
package ratelimit

// Limiter determines whether a request from a given key (typically
// client IP) should be allowed or rejected.
//
// This is an interface — not a concrete type — so the middleware
// doesn't know or care whether limits are tracked in local memory
// or in Redis. The middleware calls Allow(key), the implementation
// decides how.
//
// At the machine level, an interface value is a fat pointer:
//
//	+----------------+----------------+
//	| *itab          | *data          |
//	| type+methods   | actual impl   |
//	+----------------+----------------+
//
// Calling Allow() through the interface: load itab, load function
// pointer from itab's method table, indirect CALL. Two memory reads
// plus the call. Negligible cost per request compared to the actual
// rate limit check.
type Limiter interface {
	// Allow reports whether a request from the given key should be
	// permitted. Returns true if allowed, false if rate-limited.
	Allow(key string) bool
}
