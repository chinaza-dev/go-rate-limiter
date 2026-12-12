package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time          { return c.t }
func (c *fakeClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestLimiter(rate float64, burst int) (*Limiter, *fakeClock) {
	clock := &fakeClock{t: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	return New(rate, burst, WithClock(clock.Now), WithIdleTTL(time.Minute)), clock
}

func TestBurstThenRefill(t *testing.T) {
	l, clock := newTestLimiter(1, 2)

	if d := l.Allow("a"); !d.Allowed || d.Remaining != 1 {
		t.Fatalf("first request: %+v", d)
	}
	if d := l.Allow("a"); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("second request: %+v", d)
	}

	d := l.Allow("a")
	if d.Allowed || d.RetryAfter != time.Second {
		t.Fatalf("third request should be denied with 1s retry: %+v", d)
	}

	clock.Advance(500 * time.Millisecond)
	if d := l.Allow("a"); d.Allowed || d.RetryAfter != 500*time.Millisecond {
		t.Fatalf("half refilled: %+v", d)
	}

	clock.Advance(500 * time.Millisecond)
	if d := l.Allow("a"); !d.Allowed {
		t.Fatalf("should be allowed after refill: %+v", d)
	}
}

func TestKeysAreIndependent(t *testing.T) {
	l, _ := newTestLimiter(1, 1)
	l.Allow("a")
	if d := l.Allow("b"); !d.Allowed {
		t.Fatal("key b should have its own bucket")
	}
}

func TestRefillIsCappedAtBurst(t *testing.T) {
	l, clock := newTestLimiter(10, 3)
	l.Allow("a")
	clock.Advance(time.Hour)
	if d := l.Allow("a"); d.Remaining != 2 {
		t.Fatalf("remaining = %d, want 2", d.Remaining)
	}
}

func TestEvictRemovesIdleBuckets(t *testing.T) {
	l, clock := newTestLimiter(1, 1)
	l.Allow("old")
	clock.Advance(2 * time.Minute)
	l.Allow("fresh")

	if n := l.Evict(); n != 1 || l.Len() != 1 {
		t.Fatalf("evicted %d, remaining %d", n, l.Len())
	}
}

func TestConcurrentAllowNeverExceedsBurst(t *testing.T) {
	l, _ := newTestLimiter(1, 50)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow("shared").Allowed {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 50 {
		t.Fatalf("allowed = %d, want 50", allowed)
	}
}

func TestMiddlewareReturns429WithHeaders(t *testing.T) {
	l, _ := newTestLimiter(1, 1)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := Middleware(l, ClientIP, ok)

	do := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.7:51234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(); rec.Code != http.StatusOK || rec.Header().Get("RateLimit-Remaining") != "0" {
		t.Fatalf("first: code=%d headers=%v", rec.Code, rec.Header())
	}
	rec := do()
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("second: code=%d headers=%v", rec.Code, rec.Header())
	}
}
