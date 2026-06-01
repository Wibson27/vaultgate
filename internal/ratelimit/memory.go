package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// InMemory implements Limiter using per-key token buckets stored in a
// sync.Map. Each key (client IP) gets a *rate.Limiter from golang.org/x/time.
//
// Token bucket algorithm:
//   - Bucket starts full at `burst` tokens
//   - Tokens are added at `rps` per second (continuously, not in chunks)
//   - Each Allow() consumes 1 token
//   - If bucket is empty → request denied (429)
//   - Bucket never exceeds `burst` — excess tokens discarded
//
// The rate.Limiter tracks the last event time and computed token count
// as float64 — not an actual counter that gets incremented every second.
// When Allow() is called, it computes: tokens = min(burst, tokens + elapsed * rps).
// If tokens >= 1, subtract 1 and allow. Otherwise deny. This is O(1) per
// call with no background goroutine refilling buckets.
//
// Memory layout per client:
//
//	sync.Map entry:
//	  key:   string (client IP, ~15-45 bytes for IPv4/IPv6)
//	  value: *rate.Limiter (~64 bytes — mutex + last time + tokens + limit + burst)
//
// For 10,000 concurrent clients: ~1MB. Negligible.
//
// Cleanup: stale limiters (clients that disappeared) are evicted by a
// background goroutine every cleanupInterval. Without cleanup, the map
// grows unbounded — a slow memory leak proportional to unique client IPs.
type InMemory struct {
	clients  sync.Map // map[string]*rate.Limiter
	rps      rate.Limit
	burst    int
	stopOnce sync.Once
	done     chan struct{}
}

// NewInMemory creates an in-memory rate limiter.
//
//   - rps: sustained requests per second allowed per client
//   - burst: maximum burst size (peak requests in a short window)
//   - cleanupInterval: how often to scan and evict stale client entries
//
// The caller must call Stop() when the limiter is no longer needed to
// stop the background cleanup goroutine.
func NewInMemory(rps float64, burst int, cleanupInterval time.Duration) *InMemory {
	im := &InMemory{
		rps:   rate.Limit(rps),
		burst: burst,
		done:  make(chan struct{}),
	}

	go im.cleanup(cleanupInterval)

	return im
}

// Allow checks if a request from the given key should be permitted.
// Thread-safe — sync.Map handles concurrent reads, and each rate.Limiter
// uses an internal mutex for its token accounting.
func (im *InMemory) Allow(key string) bool {
	// LoadOrStore is atomic: if the key exists, returns the existing limiter.
	// If not, creates a new one and stores it. No race between check and insert.
	v, _ := im.clients.LoadOrStore(key, rate.NewLimiter(im.rps, im.burst))
	limiter := v.(*rate.Limiter)
	return limiter.Allow()
}

// Stop shuts down the background cleanup goroutine. Safe to call multiple
// times (sync.Once ensures the channel is closed exactly once).
func (im *InMemory) Stop() {
	im.stopOnce.Do(func() {
		close(im.done)
	})
}

// cleanup periodically scans the clients map and removes entries for
// clients that haven't made a request recently (their bucket is full,
// meaning no tokens were consumed).
//
// A full bucket means: tokens == burst. This happens when enough time
// has passed since the last request that the bucket refilled completely.
// If a client hasn't been seen in burst/rps seconds, their bucket is
// full — safe to evict. They'll get a fresh limiter on their next request.
func (im *InMemory) cleanup(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-im.done:
			return
		case <-ticker.C:
			im.clients.Range(func(key, value any) bool {
				limiter := value.(*rate.Limiter)
				// A full bucket means no recent activity.
				// AllowN with 0 tokens always returns true but also
				// triggers the internal token recomputation.
				// We use Tokens() to check the current count without
				// consuming any.
				if limiter.Tokens() >= float64(im.burst) {
					im.clients.Delete(key)
				}
				return true // continue iteration
			})
		}
	}
}
