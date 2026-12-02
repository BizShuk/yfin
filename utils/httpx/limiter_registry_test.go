package httpx

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRateLimiterRegistryIsolatesHosts(t *testing.T) {
	t.Parallel()

	registry := newRateLimiterRegistry()
	hostA := registry.forHost("QUERY1.FINANCE.YAHOO.COM", 1, 1)
	hostAAgain := registry.forHost("query1.finance.yahoo.com:443", 1, 1)
	hostB := registry.forHost("finance.yahoo.com", 0.7, 1)

	assert.Same(t, hostA, hostAAgain)
	assert.NotSame(t, hostA, hostB)

	require.NoError(t, hostA.Wait(context.Background()))
	require.NoError(t, hostB.Wait(context.Background()))
}

func TestClientRateLimiterIsScopedByHost(t *testing.T) {
	t.Parallel()

	config := DefaultConfig()
	config.QPS = 1
	config.Burst = 1
	config.MaxAttempts = 1
	client := NewClient(config)
	client.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	})

	requestA, err := http.NewRequest(http.MethodGet, "https://query1.finance.yahoo.com/a", nil)
	require.NoError(t, err)
	response, err := client.Do(context.Background(), requestA)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	requestB, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://finance.yahoo.com/b", nil)
	require.NoError(t, err)
	response, err = client.Do(ctx, requestB)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
}
