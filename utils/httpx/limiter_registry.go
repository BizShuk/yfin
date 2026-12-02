package httpx

import (
	"strings"
	"sync"

	gohttp "github.com/bizshuk/gosdk/v2/http"
)

// rateLimiterRegistry owns one gosdk token bucket per normalized upstream host.
type rateLimiterRegistry struct {
	mu       sync.Mutex
	limiters map[string]*gohttp.RateLimiter
}

func newRateLimiterRegistry() *rateLimiterRegistry {
	return &rateLimiterRegistry{limiters: make(map[string]*gohttp.RateLimiter)}
}

func (r *rateLimiterRegistry) forHost(host string, qps float64, burst int) *gohttp.RateLimiter {
	key := normalizeProfileHost(host)
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(host))
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if limiter, ok := r.limiters[key]; ok {
		return limiter
	}
	limiter, err := gohttp.NewRateLimiter(gohttp.WithQPS(qps), gohttp.WithBurst(burst))
	if err != nil {
		panic(err)
	}
	r.limiters[key] = limiter
	return limiter
}
