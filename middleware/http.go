// Package middleware provides HTTP middleware for rate limiting.
package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/adsha27/go-ratelimit/ratelimit"
)

// KeyFunc extracts the rate limit key from a request.
// Common implementations: IP address, user ID from auth header, API key.
type KeyFunc func(r *http.Request) string

// IPKey extracts the client IP from the request (X-Forwarded-For or RemoteAddr).
func IPKey(r *http.Request) string {
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}

// RateLimit returns an HTTP middleware that enforces the limiter.
// Rejected requests get a 429 with Retry-After and X-RateLimit-* headers.
// keyFn defaults to IPKey if nil.
func RateLimit(limiter *ratelimit.Limiter, keyFn KeyFunc) func(http.Handler) http.Handler {
	if keyFn == nil {
		keyFn = IPKey
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFn(r)
			res, err := limiter.Allow(r.Context(), key)
			if err != nil {
				http.Error(w, "rate limiter error", http.StatusInternalServerError)
				return
			}

			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))

			if !res.Allowed {
				retryAfter := int(res.ResetIn.Seconds()) + 1
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(
					time.Now().Add(res.ResetIn).Unix(), 10,
				))
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
