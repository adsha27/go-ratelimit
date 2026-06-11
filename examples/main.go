// Example: HTTP server with IP-based rate limiting.
// Each IP is allowed 10 requests per minute.
//
// Run:
//   docker run -p 6379:6379 redis:7-alpine
//   go run examples/main.go
//   curl -i http://localhost:8080/hello
package main

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/adsha27/go-ratelimit/middleware"
	"github.com/adsha27/go-ratelimit/ratelimit"
	"github.com/redis/go-redis/v9"
)

func main() {
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})

	limiter := ratelimit.New(rdb,
		10,           // 10 requests
		time.Minute,  // per minute
		"example:ip:", // key prefix
	)

	mux := http.NewServeMux()
	mux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		remaining := w.Header().Get("X-RateLimit-Remaining")
		fmt.Fprintf(w, "Hello! You have %s requests left this minute.\n", remaining)
	})

	handler := middleware.RateLimit(limiter, middleware.IPKey)(mux)

	log.Println("listening on :8080 — 10 req/min per IP")
	log.Fatal(http.ListenAndServe(":8080", handler))
}
