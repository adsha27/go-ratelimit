# go-ratelimit

Redis-backed sliding window rate limiter for Go. Atomic operations, accurate window tracking, HTTP middleware included.

The sliding window avoids the burst-at-boundary problem of fixed windows: a limit of 100 req/min means no more than 100 requests in any rolling 60-second window, not per calendar minute.

## Install

```bash
go get github.com/adsha27/go-ratelimit
```

## Usage

```go
import (
    "github.com/adsha27/go-ratelimit/ratelimit"
    "github.com/adsha27/go-ratelimit/middleware"
)

rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})

limiter := ratelimit.New(rdb,
    100,          // 100 requests
    time.Minute,  // per minute
    "api:",       // key prefix
)

// Check a single key
res, err := limiter.Allow(ctx, userID)
if !res.Allowed {
    // res.ResetIn tells you when the window clears
}

// HTTP middleware
handler := middleware.RateLimit(limiter, middleware.IPKey)(myHandler)
```

The middleware adds standard headers:

```
X-RateLimit-Remaining: 47
Retry-After: 23          (only on 429)
X-RateLimit-Reset: ...   (Unix timestamp)
```

## How it works

Each key maps to a Redis sorted set. Member scores are nanosecond timestamps.

On every `Allow` call:
1. `ZREMRANGEBYSCORE` removes entries older than `now - window` (atomic)
2. `ZCARD` counts remaining entries
3. If under limit: `ZADD` records the new request, `EXPIRE` sets TTL

The two steps are pipelined in a transaction. No Lua script needed.

## Benchmark

```
BenchmarkAllow-10    4823 ns/op    (~207k req/s single key, parallel)
```

Run: `go test -bench=. -benchtime=5s ./ratelimit/`

Requires Redis on localhost:6379. Tests skip cleanly if Redis isn't available.

## Run the example

```bash
docker run -p 6379:6379 redis:7-alpine
go run examples/main.go
curl -i http://localhost:8080/hello
```

## Custom key function

```go
// Rate limit by API key from header instead of IP
byAPIKey := func(r *http.Request) string {
    return r.Header.Get("X-API-Key")
}
handler := middleware.RateLimit(limiter, byAPIKey)(myHandler)
```
