# go-rate-limiter

A dependency-free, per-client token-bucket rate limiter for Go HTTP services.

- One bucket per key (client IP by default, or any `KeyFunc` such as an API key)
- Sustained rate plus configurable burst
- Standard `RateLimit-Limit`, `RateLimit-Remaining` and `Retry-After` headers, `429 Too Many Requests` when exceeded
- Idle bucket eviction so memory does not grow with every client ever seen
- Safe for concurrent use; tested with the race detector
- Injectable clock for deterministic tests

## Install

```bash
go get github.com/chinaza-dev/go-rate-limiter
```

## Usage

```go
limiter := ratelimit.New(5, 10) // 5 req/s sustained, bursts of 10

handler := ratelimit.Middleware(limiter, ratelimit.ClientIP, mux)
http.ListenAndServe(":8080", handler)
```

Key by API key instead of IP:

```go
byAPIKey := func(r *http.Request) string { return r.Header.Get("X-API-Key") }
handler := ratelimit.Middleware(limiter, byAPIKey, mux)
```

Run the example and try it:

```bash
go run ./example
for i in $(seq 1 15); do curl -s -o /dev/null -w "%{http_code}\n" localhost:8080/hello; done
```

## How it works

Each bucket holds up to `burst` tokens and refills continuously at `rate` tokens per second. A request spends one token; with none left, the limiter reports how long until the next token arrives, which becomes `Retry-After`. Refill is computed lazily on each call, so there is no background ticker per client.

## Tests

```bash
go test -race -cover ./...
```
