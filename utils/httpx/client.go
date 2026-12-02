// client.go — resilient Client with token-bucket rate limiting and
// exponential-backoff-with-jitter retries.
package httpx

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"sync"
	"time"

	"github.com/bizshuk/yfin/utils/obsv"
)

// Config holds HTTP client configuration
type Config struct {
	BaseURL          string
	Timeout          time.Duration
	IdleTimeout      time.Duration
	MaxConnsPerHost  int
	MaxAttempts      int
	BackoffBaseMs    int
	BackoffJitterMs  int
	MaxDelayMs       int
	QPS              float64
	Burst            int
	CircuitWindow    time.Duration
	FailureThreshold int
	// FailureRateThreshold selects rolling failure-rate mode when
	// FailureThreshold is zero. Valid values are in (0, 1].
	FailureRateThreshold float64
	// MinimumRequests gates rate-mode opening until the active window has
	// enough logical request outcomes.
	MinimumRequests int
	ResetTimeout    time.Duration
	UserAgent       string
	// MaxBodyBytes caps the size of a single response body (after gzip
	// decompression). 0 means unlimited. When the limit is exceeded
	// Caller.Get returns ErrBodyTooLarge.
	MaxBodyBytes int64
	// WrapTransport decorates the shared HTTP transport. It is intended for
	// process-local instrumentation and deterministic fault injection; it is
	// never loaded from YAML.
	WrapTransport func(http.RoundTripper) http.RoundTripper
}

// DefaultConfig returns a sensible default configuration
func DefaultConfig() *Config {
	return &Config{
		BaseURL:              "https://query1.finance.yahoo.com",
		Timeout:              30 * time.Second,
		IdleTimeout:          90 * time.Second,
		MaxConnsPerHost:      10,
		MaxAttempts:          3,     // Reduced to avoid overwhelming the API
		BackoffBaseMs:        200,   // Increased base delay
		BackoffJitterMs:      100,   // Increased jitter
		MaxDelayMs:           10000, // Increased max delay
		QPS:                  1.0,   // Reduced QPS to be more conservative
		Burst:                3,     // Reduced burst size
		CircuitWindow:        60 * time.Second,
		FailureThreshold:     0,
		FailureRateThreshold: 0.30,
		MinimumRequests:      10,
		ResetTimeout:         30 * time.Second,
		UserAgent:            "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/91.0.4472.124 Safari/537.36",
	}
}

// Client provides a robust HTTP client with retry, backoff, rate limiting, and circuit breaker
type Client struct {
	config          *Config
	httpClient      *http.Client
	jar             *cookiejar.Jar
	rateLimiters    *rateLimiterRegistry
	circuitBreakers *circuitBreakerRegistry
	profileMu       sync.RWMutex
	profiles        map[string]HostProfile
	reqMW           []RequestMiddleware
	respMW          []ResponseMiddleware
}

// NewClient creates a new HTTP client with the given configuration
func NewClient(config *Config) *Client {
	if config == nil {
		config = DefaultConfig()
	}

	// Create cookie jar for persistent cookie storage (required for Yahoo crumb auth)
	jar, _ := cookiejar.New(nil)

	// Create HTTP client with timeouts and connection pooling.
	// DisableCompression=true lets readBody handle gzip explicitly so the
	// Content-Encoding response header is preserved for Meta.Gzip.
	baseTransport := &http.Transport{
		IdleConnTimeout:    config.IdleTimeout,
		MaxConnsPerHost:    config.MaxConnsPerHost,
		DisableCompression: true,
		DisableKeepAlives:  false,
	}
	transport := http.RoundTripper(baseTransport)
	if config.WrapTransport != nil {
		transport = config.WrapTransport(transport)
	}

	httpClient := &http.Client{
		Timeout:   config.Timeout,
		Jar:       jar,
		Transport: transport,
	}

	return &Client{
		config:          config,
		httpClient:      httpClient,
		jar:             jar,
		rateLimiters:    newRateLimiterRegistry(),
		circuitBreakers: newCircuitBreakerRegistry(config),
		profiles:        make(map[string]HostProfile),
	}
}

// Do executes an HTTP request with retry, backoff, rate limiting, and circuit breaker
func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	// Build (or retrieve) the per-request side-channel that middleware
	// reads / writes. `Get` pre-populates meta via context so it can
	// read the same pointer back; callers that invoke Do directly get
	// a fresh Meta seeded from the request URL.
	meta, _ := ctx.Value(ctxMetaKey{}).(*Meta)
	if meta == nil {
		meta = &Meta{Host: req.URL.Host, Endpoint: extractEndpoint(req.URL.Path)}
	}

	// Set User-Agent as a baseline; request middleware may override.
	req.Header.Set("User-Agent", c.config.UserAgent)
	profile, hasProfile := c.applyProfileDefaults(req, meta)

	// Run request middleware (UA / crumb / browser headers) once per call.
	if err := c.runRequestMW(req, meta); err != nil {
		return nil, err
	}

	// Extract endpoint from URL path for observability
	endpoint := meta.Endpoint

	// Start fetch span
	ctx, span := obsv.StartIngestFetchSpan(ctx, endpoint, "", "", req.URL.String(), 0)
	defer span.End()

	// Circuit state is isolated by upstream authority and optional logical
	// request group. The request context is the group source.
	group := circuitGroupFromContext(req.Context())
	breaker := c.circuitBreakers.forRequest(req.URL.Host, group)
	if !breaker.Allow() {
		obsv.RecordRequest(endpoint, "error", "circuit_open")
		obsv.RecordSpanError(span, ErrCircuitOpen)
		return nil, ErrCircuitOpen
	}
	outcome := circuitOutcomeNeutral
	defer func() { breaker.record(outcome) }()

	// Rate limiting is isolated per upstream hostname. Registered profiles
	// override the client fallback without changing breaker identity.
	qps, burst := c.config.QPS, c.config.Burst
	if hasProfile {
		if profile.QPS > 0 {
			qps = profile.QPS
		}
		if profile.Burst > 0 {
			burst = profile.Burst
		}
	}
	limiter := c.rateLimiters.forHost(req.URL.Hostname(), qps, burst)
	if err := limiter.Wait(ctx); err != nil {
		obsv.RecordRequest(endpoint, "error", "rate_limit")
		obsv.RecordSpanError(span, err)
		return nil, fmt.Errorf("rate limiter: %w", err)
	}

	var lastErr error
	startTime := time.Now()

	for attempt := 0; attempt < c.config.MaxAttempts; attempt++ {
		if attempt > 0 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, fmt.Errorf("httpx: rewind request body: %w", err)
			}
			req.Body = body
		}
		// Execute request with the shared client
		resp, err := c.httpClient.Do(req.WithContext(ctx))
		if err != nil {
			lastErr = err

			// Record retry
			if attempt > 0 {
				obsv.RecordRetry(endpoint, "network_error")
			}

			if !c.shouldRetry(err, attempt) {
				if ctx.Err() == nil {
					outcome = circuitOutcomeFailure
				}
				obsv.RecordRequest(endpoint, "error", "network_error")
				obsv.RecordRequestLatency(endpoint, time.Since(startTime))
				obsv.RecordSpanError(span, err)
				meta.Attempts = attempt + 1
				meta.Duration = time.Since(startTime)
				return nil, err
			}
		} else {
			// Check if response indicates retry
			if c.shouldRetryResponse(resp, attempt) {
				resp.Body.Close()
				lastErr = NewHTTPError(resp.StatusCode, http.StatusText(resp.StatusCode), nil)

				// Record retry
				if attempt > 0 {
					obsv.RecordRetry(endpoint, fmt.Sprintf("http_%d", resp.StatusCode))
				}

				// Don't return here, continue to backoff and retry
			} else {
				// Check if this is actually a success or a failure we can't retry
				if c.isSuccessResponse(resp) {
					// Success
					outcome = circuitOutcomeSuccess
					obsv.RecordRequest(endpoint, "success", fmt.Sprintf("%d", resp.StatusCode))
					obsv.RecordRequestLatency(endpoint, time.Since(startTime))
					obsv.UpdateIngestFetchSpan(span, resp.StatusCode, resp.ContentLength, time.Since(startTime))
					meta.Status = resp.StatusCode
					meta.Gzip = resp.Header.Get("Content-Encoding") == "gzip"
					meta.Attempts = attempt + 1
					meta.Duration = time.Since(startTime)
					c.runResponseMW(resp, meta)
					return resp, nil
				} else {
					// Failure that we can't retry (e.g., 400, 404, etc.)
					resp.Body.Close()
					lastErr = NewHTTPError(resp.StatusCode, http.StatusText(resp.StatusCode), nil)

					// A received response proves upstream availability unless it is
					// a rate-limit or server-side failure.
					if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
						outcome = circuitOutcomeFailure
					} else {
						outcome = circuitOutcomeSuccess
					}

					obsv.RecordRequest(endpoint, "error", fmt.Sprintf("%d", resp.StatusCode))
					obsv.RecordRequestLatency(endpoint, time.Since(startTime))
					obsv.RecordSpanError(span, lastErr)
					meta.Status = resp.StatusCode
					meta.Gzip = resp.Header.Get("Content-Encoding") == "gzip"
					meta.Attempts = attempt + 1
					meta.Duration = time.Since(startTime)
					return nil, lastErr
				}
			}
		}

		// Calculate backoff delay
		delay := c.calculateBackoff(attempt)

		// Record backoff
		obsv.RecordBackoff(endpoint, "retry")
		obsv.RecordBackoffSleep(endpoint, delay)

		// Wait with context cancellation support
		select {
		case <-ctx.Done():
			obsv.RecordRequest(endpoint, "error", "context_canceled")
			obsv.RecordSpanError(span, ctx.Err())
			meta.Attempts = attempt + 1
			meta.Duration = time.Since(startTime)
			return nil, ctx.Err()
		case <-time.After(delay):
			// Continue to next attempt
		}
	}

	if ctx.Err() == nil {
		outcome = circuitOutcomeFailure
	}
	obsv.RecordRequest(endpoint, "error", "max_attempts")
	obsv.RecordRequestLatency(endpoint, time.Since(startTime))
	obsv.RecordSpanError(span, fmt.Errorf("max attempts exceeded: %w", lastErr))
	meta.Attempts = c.config.MaxAttempts
	meta.Duration = time.Since(startTime)
	return nil, fmt.Errorf("max attempts exceeded: %w", lastErr)
}

// shouldRetry determines if an error should trigger a retry
func (c *Client) shouldRetry(err error, attempt int) bool {
	if attempt >= c.config.MaxAttempts-1 {
		return false
	}

	// Network errors, timeouts, and context cancellation should be retried
	if err == context.DeadlineExceeded || err == context.Canceled {
		return true
	}

	// Check for network errors (connection refused, etc.)
	if _, ok := err.(*TransportError); ok {
		return true
	}

	return false
}

// shouldRetryResponse determines if an HTTP response should trigger a retry
func (c *Client) shouldRetryResponse(resp *http.Response, attempt int) bool {
	if attempt >= c.config.MaxAttempts-1 {
		return false
	}

	// Retry on server errors and rate limiting
	switch resp.StatusCode {
	case 429, 500, 502, 503, 504:
		return true
	case 400, 401, 403, 404, 422:
		return false // Fatal errors
	default:
		return false
	}
}

// isSuccessResponse determines if an HTTP response represents success
func (c *Client) isSuccessResponse(resp *http.Response) bool {
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

// calculateBackoff calculates the backoff delay with exponential backoff and jitter
func (c *Client) calculateBackoff(attempt int) time.Duration {
	// Exponential backoff: base * 2^attempt
	baseDelay := time.Duration(c.config.BackoffBaseMs) * time.Millisecond
	exponentialDelay := baseDelay * time.Duration(math.Pow(2, float64(attempt)))

	// Add jitter
	var jitter time.Duration
	if c.config.BackoffJitterMs > 0 {
		jitter = time.Duration(rand.Intn(c.config.BackoffJitterMs)) * time.Millisecond
	}

	// Cap at max delay
	totalDelay := exponentialDelay + jitter
	maxDelay := time.Duration(c.config.MaxDelayMs) * time.Millisecond

	if totalDelay > maxDelay {
		totalDelay = maxDelay
	}

	return totalDelay
}

// RateLimiter implements a token bucket rate limiter
type RateLimiter struct {
	tokens   float64
	capacity float64
	rate     float64
	lastTime time.Time
	now      func() time.Time
	mu       sync.Mutex
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(qps float64, burst int) *RateLimiter {
	if qps <= 0 {
		panic("httpx: rate limit qps must be greater than zero")
	}
	if burst <= 0 {
		panic("httpx: rate limit burst must be greater than zero")
	}
	now := time.Now
	return &RateLimiter{
		tokens:   float64(burst),
		capacity: float64(burst),
		rate:     qps,
		lastTime: now(),
		now:      now,
	}
}

// Wait blocks until a token is available
func (r *RateLimiter) Wait(ctx context.Context) error {
	r.mu.Lock()

	now := r.now()
	if now.After(r.lastTime) {
		elapsed := now.Sub(r.lastTime)
		r.tokens += r.rate * elapsed.Seconds()
		if r.tokens > r.capacity {
			r.tokens = r.capacity
		}
		r.lastTime = now
	}

	// Check if we have a token available
	if r.tokens >= 1.0 {
		r.tokens -= 1.0
		r.mu.Unlock()
		return nil
	}

	// Reserve the next token while holding the lock. lastTime may move into
	// the future so concurrent waiters queue behind this reservation instead
	// of waking together and exceeding the configured QPS.
	base := now
	deficit := 1.0 - r.tokens
	if r.lastTime.After(now) {
		base = r.lastTime
		deficit = 1.0
	}
	delay := time.Duration(math.Ceil(deficit / r.rate * float64(time.Second)))
	readyAt := base.Add(delay)
	waitTime := readyAt.Sub(now)
	r.tokens = 0
	r.lastTime = readyAt

	// Release the lock before waiting
	r.mu.Unlock()

	// Wait with context cancellation
	timer := time.NewTimer(waitTime)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Jar returns the cookie jar used by this client.
func (c *Client) Jar() *cookiejar.Jar { return c.jar }

// extractEndpoint provides a domain-neutral fallback for unregistered hosts.
func extractEndpoint(path string) string {
	return CommonEndpointFn(path)
}
