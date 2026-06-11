package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/adsha27/go-ratelimit/ratelimit"
	"github.com/redis/go-redis/v9"
)

func newTestLimiter(t *testing.T, limit int, window time.Duration) *ratelimit.Limiter {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379", DB: 15})
	t.Cleanup(func() { rdb.FlushDB(context.Background()); rdb.Close() })
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Skipf("Redis not available: %v", err)
	}
	return ratelimit.New(rdb, limit, window, "test:")
}

func TestAllowUnderLimit(t *testing.T) {
	l := newTestLimiter(t, 5, time.Minute)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		res, err := l.Allow(ctx, "user1")
		if err != nil {
			t.Fatal(err)
		}
		if !res.Allowed {
			t.Fatalf("request %d should be allowed, got denied", i+1)
		}
	}
}

func TestDenyAtLimit(t *testing.T) {
	l := newTestLimiter(t, 3, time.Minute)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		l.Allow(ctx, "user2")
	}

	res, err := l.Allow(ctx, "user2")
	if err != nil {
		t.Fatal(err)
	}
	if res.Allowed {
		t.Fatal("4th request should be denied")
	}
	if res.Remaining != 0 {
		t.Errorf("remaining should be 0, got %d", res.Remaining)
	}
}

func TestRemainingDecrement(t *testing.T) {
	l := newTestLimiter(t, 10, time.Minute)
	ctx := context.Background()

	res1, _ := l.Allow(ctx, "user3")
	if res1.Remaining != 9 {
		t.Errorf("expected 9 remaining after first request, got %d", res1.Remaining)
	}

	res2, _ := l.Allow(ctx, "user3")
	if res2.Remaining != 8 {
		t.Errorf("expected 8 remaining after second request, got %d", res2.Remaining)
	}
}

func TestIndependentKeys(t *testing.T) {
	l := newTestLimiter(t, 2, time.Minute)
	ctx := context.Background()

	l.Allow(ctx, "keyA")
	l.Allow(ctx, "keyA")
	denyA, _ := l.Allow(ctx, "keyA")
	if denyA.Allowed {
		t.Fatal("keyA should be denied after 2 requests")
	}

	allowB, _ := l.Allow(ctx, "keyB")
	if !allowB.Allowed {
		t.Fatal("keyB should still be allowed — independent window")
	}
}

func TestSlidingWindowExpiry(t *testing.T) {
	window := 200 * time.Millisecond
	l := newTestLimiter(t, 2, window)
	ctx := context.Background()

	l.Allow(ctx, "sliding")
	l.Allow(ctx, "sliding")
	denied, _ := l.Allow(ctx, "sliding")
	if denied.Allowed {
		t.Fatal("should be denied at limit")
	}

	time.Sleep(window + 50*time.Millisecond)

	allowed, _ := l.Allow(ctx, "sliding")
	if !allowed.Allowed {
		t.Fatal("should be allowed after window expires")
	}
}

func BenchmarkAllow(b *testing.B) {
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379", DB: 14})
	defer rdb.FlushDB(context.Background())
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		b.Skipf("Redis not available: %v", err)
	}
	l := ratelimit.New(rdb, 1000000, time.Minute, "bench:")
	ctx := context.Background()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			l.Allow(ctx, "bench-key")
		}
	})
}
