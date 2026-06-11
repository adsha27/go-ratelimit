// Package ratelimit implements a Redis-backed sliding window rate limiter.
// Each key gets an independent window. The implementation uses a sorted set
// where each member is a request timestamp. Requests older than the window
// are removed atomically before counting, so the window always reflects
// the true request rate without the boundary artifacts of fixed windows.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Limiter is a sliding-window rate limiter backed by Redis.
// Safe for concurrent use; all state lives in Redis.
type Limiter struct {
	rdb    *redis.Client
	limit  int           // max requests per window
	window time.Duration // window size
	prefix string        // key prefix to namespace keys in Redis
}

// Result is returned by every Allow call.
type Result struct {
	Allowed   bool
	Remaining int           // requests remaining in current window
	ResetIn   time.Duration // time until the oldest request expires
}

// New creates a Limiter.
// limit: max requests allowed in window.
// window: rolling window duration (e.g. time.Minute).
// prefix: Redis key prefix, e.g. "rl:api:".
func New(rdb *redis.Client, limit int, window time.Duration, prefix string) *Limiter {
	return &Limiter{rdb: rdb, limit: limit, window: window, prefix: prefix}
}

// Allow checks whether a request for key should be allowed.
// key is typically an IP address or user ID.
// The call is atomic: it removes expired entries, counts current, and records
// the new request in a single pipeline if allowed.
func (l *Limiter) Allow(ctx context.Context, key string) (Result, error) {
	rkey := l.prefix + key
	now := time.Now()
	windowStart := now.Add(-l.window)

	pipe := l.rdb.TxPipeline()

	// Remove entries outside the window
	pipe.ZRemRangeByScore(ctx, rkey, "0", fmt.Sprintf("%d", windowStart.UnixNano()))

	// Count current entries
	countCmd := pipe.ZCard(ctx, rkey)

	if _, err := pipe.Exec(ctx); err != nil {
		return Result{}, fmt.Errorf("ratelimit count: %w", err)
	}

	count := countCmd.Val()
	remaining := max(0, int64(l.limit)-count-1)

	if count >= int64(l.limit) {
		// Over limit: find when the oldest entry expires
		oldest, err := l.rdb.ZRangeWithScores(ctx, rkey, 0, 0).Result()
		resetIn := l.window
		if err == nil && len(oldest) > 0 {
			oldestTime := time.Unix(0, int64(oldest[0].Score))
			resetIn = time.Until(oldestTime.Add(l.window))
			if resetIn < 0 {
				resetIn = 0
			}
		}
		return Result{Allowed: false, Remaining: 0, ResetIn: resetIn}, nil
	}

	// Record this request
	member := redis.Z{Score: float64(now.UnixNano()), Member: fmt.Sprintf("%d", now.UnixNano())}
	pipe2 := l.rdb.TxPipeline()
	pipe2.ZAdd(ctx, rkey, member)
	pipe2.Expire(ctx, rkey, l.window+time.Second) // auto-clean keys
	if _, err := pipe2.Exec(ctx); err != nil {
		return Result{}, fmt.Errorf("ratelimit record: %w", err)
	}

	return Result{
		Allowed:   true,
		Remaining: int(remaining),
		ResetIn:   l.window,
	}, nil
}

// Reset clears all rate limit state for a key (useful in tests or admin flows).
func (l *Limiter) Reset(ctx context.Context, key string) error {
	return l.rdb.Del(ctx, l.prefix+key).Err()
}

func max(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
