package ratelimit

import (
	"testing"
	"time"
)

func TestInMemory_AllowBurst(t *testing.T) {
	im := NewInMemory(10, 3, 5*time.Minute)
	defer im.Stop()

	for i := 0; i < 3; i++ {
		if !im.Allow("client-1") {
			t.Errorf("request %d should be allowed (within burst)", i+1)
		}
	}
}

func TestInMemory_RejectOverBurst(t *testing.T) {
	im := NewInMemory(1, 2, 5*time.Minute)
	defer im.Stop()

	// Consume burst.
	im.Allow("client-1")
	im.Allow("client-1")

	// Third should be denied.
	if im.Allow("client-1") {
		t.Error("request over burst should be denied")
	}
}

func TestInMemory_PerKey(t *testing.T) {
	im := NewInMemory(1, 1, 5*time.Minute)
	defer im.Stop()

	// Client A uses their token.
	if !im.Allow("client-a") {
		t.Error("client-a first request should be allowed")
	}
	if im.Allow("client-a") {
		t.Error("client-a second request should be denied")
	}

	// Client B should still have their own bucket.
	if !im.Allow("client-b") {
		t.Error("client-b first request should be allowed")
	}
}

func TestInMemory_Refill(t *testing.T) {
	// 10 tokens/sec, burst of 1 → bucket refills in 100ms.
	im := NewInMemory(10, 1, 5*time.Minute)
	defer im.Stop()

	// Consume the burst.
	if !im.Allow("client-1") {
		t.Fatal("first request should be allowed")
	}
	if im.Allow("client-1") {
		t.Fatal("second request should be denied (no tokens)")
	}

	// Wait for refill (1 token at 10/sec = 100ms, add buffer).
	time.Sleep(200 * time.Millisecond)

	if !im.Allow("client-1") {
		t.Error("request after refill should be allowed")
	}
}

func TestInMemory_Stop(t *testing.T) {
	im := NewInMemory(10, 10, 100*time.Millisecond)

	// Stop should not panic when called multiple times.
	im.Stop()
	im.Stop()
}
