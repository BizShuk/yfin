// central_bank.go — facade handle for central bank policy rates (BIS
// WS_CBPOL + 中央銀行 EG28D01). CentralBankClient fetches live;
// CachedCentralBankClient keeps one snapshot per day under
// <rawRoot>/central-bank/policy-rates/<YYYY-MM-DD>.json.
package facade

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/svc/centralbank"
	cacheutil "github.com/bizshuk/yfin/utils/cache"
	"github.com/bizshuk/yfin/utils/httpx"
)

// PolicyRate is one central bank's current policy rate and its changes.
type PolicyRate = model.PolicyRate

// PolicyRateChange is one effective policy rate change in basis points.
type PolicyRateChange = model.PolicyRateChange

// PolicyRateSnapshot is one fetch of every requested central bank.
type PolicyRateSnapshot = model.PolicyRateSnapshot

// PolicyRateHistoryStart is the window start of every cached snapshot.
var PolicyRateHistoryStart = time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)

// CentralBankCountries lists the supported country codes (XM = euro area).
func CentralBankCountries() []string { return centralbank.Countries() }

type policyRateFetcher interface {
	FetchPolicyRates(ctx context.Context, countries []string, since time.Time) (*model.PolicyRateSnapshot, error)
}

// CentralBankClient fetches policy rates live.
type CentralBankClient struct {
	inner *centralbank.Client
}

// NewCentralBankClient builds the default client: 1 QPS, 60s timeout,
// 32 MiB body cap (the full BIS daily history since 2000 is about 4 MiB; the cached window starts 2010).
func NewCentralBankClient() *CentralBankClient {
	hc := httpx.NewClient(&httpx.Config{
		Timeout:          60 * time.Second,
		IdleTimeout:      90 * time.Second,
		MaxConnsPerHost:  2,
		MaxAttempts:      3,
		BackoffBaseMs:    500,
		BackoffJitterMs:  300,
		MaxDelayMs:       5000,
		QPS:              1,
		Burst:            1,
		CircuitWindow:    60 * time.Second,
		FailureThreshold: 5,
		ResetTimeout:     30 * time.Second,
		MaxBodyBytes:     32 << 20,
		UserAgent:        twseUserAgent,
	})
	return &CentralBankClient{inner: centralbank.NewClient(hc, "", "")}
}

// NewCentralBankClientWithHTTP builds a client over a caller-supplied
// transport and endpoints (tests point it at httptest).
func NewCentralBankClientWithHTTP(caller httpx.Caller, bisURL, cbcURL string) *CentralBankClient {
	return &CentralBankClient{inner: centralbank.NewClient(caller, bisURL, cbcURL)}
}

// FetchPolicyRates returns the current rate and changes since `since` for
// each country (empty = all). Partial results come with a joined error.
func (c *CentralBankClient) FetchPolicyRates(ctx context.Context, countries []string, since time.Time) (*PolicyRateSnapshot, error) {
	return c.inner.FetchPolicyRates(ctx, countries, since)
}

// CachedCentralBankClient adds a daily read-through cache. Each snapshot
// holds every supported bank since PolicyRateHistoryStart; a partial
// fetch is returned but never cached.
type CachedCentralBankClient struct {
	upstream policyRateFetcher
	store    *cacheutil.JSONStore
	now      func() time.Time
	mu       sync.Mutex
}

// NewCachedCentralBankClient builds a cache-backed client rooted at rawRoot.
func NewCachedCentralBankClient(rawRoot string) (*CachedCentralBankClient, error) {
	return newCachedCentralBankClient(rawRoot, NewCentralBankClient(), time.Now)
}

func newCachedCentralBankClient(rawRoot string, upstream policyRateFetcher, now func() time.Time) (*CachedCentralBankClient, error) {
	if upstream == nil {
		return nil, errors.New("facade: central bank upstream is required")
	}
	store, err := cacheutil.NewJSONStore(rawRoot)
	if err != nil {
		return nil, err
	}
	return &CachedCentralBankClient{upstream: upstream, store: store, now: now}, nil
}

// PolicyRateCachePath is the raw file path, relative to rawRoot, of the
// snapshot fetched on day (YYYY-MM-DD).
func PolicyRateCachePath(day string) string {
	return filepath.Join("central-bank", "policy-rates", day+".json")
}

// FetchPolicyRates returns today's cached snapshot, or fetches and persists
// it, then keeps only the requested countries (empty = all). refresh=true
// re-downloads today's snapshot.
func (c *CachedCentralBankClient) FetchPolicyRates(ctx context.Context, countries []string, refresh bool) (*PolicyRateSnapshot, error) {
	if _, err := centralbank.Lookup(countries); err != nil {
		return nil, err
	}
	path := PolicyRateCachePath(c.now().Format(time.DateOnly))
	c.mu.Lock()
	defer c.mu.Unlock()
	if !refresh {
		var cached PolicyRateSnapshot
		err := c.store.Read(path, &cached)
		if err == nil {
			return filterPolicyRates(&cached, countries), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	snapshot, err := c.upstream.FetchPolicyRates(ctx, nil, PolicyRateHistoryStart)
	if err != nil {
		if snapshot == nil {
			return nil, err
		}
		return filterPolicyRates(snapshot, countries), err
	}
	if err := c.store.Write(path, snapshot); err != nil {
		return nil, err
	}
	return filterPolicyRates(snapshot, countries), nil
}

func filterPolicyRates(snapshot *PolicyRateSnapshot, countries []string) *PolicyRateSnapshot {
	if len(countries) == 0 {
		return snapshot
	}
	wanted := make([]string, 0, len(countries))
	for _, country := range countries {
		wanted = append(wanted, strings.ToUpper(strings.TrimSpace(country)))
	}
	filtered := *snapshot
	filtered.Rates = make([]PolicyRate, 0, len(wanted))
	for _, rate := range snapshot.Rates {
		if slices.Contains(wanted, rate.Country) {
			filtered.Rates = append(filtered.Rates, rate)
		}
	}
	return &filtered
}
