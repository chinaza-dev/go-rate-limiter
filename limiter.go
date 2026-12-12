// Package ratelimit provides a per-key token-bucket rate limiter and HTTP middleware.
package ratelimit

import (
	"math"
	"sync"
	"time"
)

// Clock returns the current time; injectable for tests.
type Clock func() time.Time

type bucket struct {
	tokens float64
	last   time.Time
}

// Limiter tracks one token bucket per key (client IP, API key, user ID...).
type Limiter struct {
	rate    float64 // tokens added per second
	burst   float64 // bucket capacity
	idleTTL time.Duration
	now     Clock

	mu      sync.Mutex
	buckets map[string]*bucket
}

// Option configures a Limiter.
type Option func(*Limiter)

// WithClock overrides the time source.
func WithClock(c Clock) Option { return func(l *Limiter) { l.now = c } }

// WithIdleTTL sets how long an unused bucket is kept before Evict removes it.
func WithIdleTTL(d time.Duration) Option { return func(l *Limiter) { l.idleTTL = d } }

// New creates a limiter allowing ratePerSecond sustained requests with bursts up to burst.
func New(ratePerSecond float64, burst int, opts ...Option) *Limiter {
	if ratePerSecond <= 0 || burst <= 0 {
		panic("ratelimit: rate and burst must be positive")
	}
	l := &Limiter{
		rate:    ratePerSecond,
		burst:   float64(burst),
		idleTTL: 10 * time.Minute,
		now:     time.Now,
		buckets: make(map[string]*bucket),
	}
	for _, opt := range opts {
		opt(l)
	}
	return l
}

// Decision is the result of a single Allow call.
type Decision struct {
	Allowed    bool
	Remaining  int
	RetryAfter time.Duration
}

// Allow consumes one token for key if available.
func (l *Limiter) Allow(key string) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}

	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(l.burst, b.tokens+elapsed*l.rate)
		b.last = now
	}

	if b.tokens >= 1 {
		b.tokens--
		return Decision{Allowed: true, Remaining: int(b.tokens)}
	}

	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return Decision{Allowed: false, Remaining: 0, RetryAfter: wait}
}

// Evict removes buckets idle for longer than the idle TTL and returns how many were removed.
func (l *Limiter) Evict() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := l.now().Add(-l.idleTTL)
	removed := 0
	for key, b := range l.buckets {
		if b.last.Before(cutoff) {
			delete(l.buckets, key)
			removed++
		}
	}
	return removed
}

// Len reports how many keys are currently tracked.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// Limit returns the bucket capacity.
func (l *Limiter) Limit() int { return int(l.burst) }
