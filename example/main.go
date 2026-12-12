// Command example runs an HTTP server limited to 5 req/s per client IP with bursts of 10.
package main

import (
	"log"
	"net/http"
	"time"

	ratelimit "github.com/chinaza-dev/go-rate-limiter"
)

func main() {
	limiter := ratelimit.New(5, 10, ratelimit.WithIdleTTL(5*time.Minute))

	// Periodically drop buckets for clients we have not seen in a while.
	go func() {
		for range time.Tick(time.Minute) {
			if n := limiter.Evict(); n > 0 {
				log.Printf("evicted %d idle clients", n)
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("hello\n"))
	})

	log.Println("listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", ratelimit.Middleware(limiter, ratelimit.ClientIP, mux)))
}
