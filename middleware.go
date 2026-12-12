package ratelimit

import (
	"math"
	"net"
	"net/http"
	"strconv"
)

// KeyFunc extracts the rate-limit key from a request.
type KeyFunc func(*http.Request) string

// ClientIP keys requests by the remote IP address (without port).
// Put a trusted proxy's real-IP handling in front of this if you run behind a load balancer.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Middleware rejects requests over the limit with 429 Too Many Requests and
// sets RateLimit-Limit, RateLimit-Remaining and Retry-After headers.
func Middleware(l *Limiter, key KeyFunc, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := l.Allow(key(r))

		w.Header().Set("RateLimit-Limit", strconv.Itoa(l.Limit()))
		w.Header().Set("RateLimit-Remaining", strconv.Itoa(d.Remaining))

		if !d.Allowed {
			secs := int(math.Ceil(d.RetryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}

		next.ServeHTTP(w, r)
	})
}
