// mops.go — facade handle for MOPS 公開資訊觀測站 summary reports
// (t163sb04 損益, t163sb05 資產負債, t163sb20 現金流量 彙總). MopsClient
// fetches live; CachedMopsClient persists each page as one raw JSON file
// under <rawRoot>/mops/<report>/<market>_<YYYY>Q<n>.json.
package facade

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/svc/mops"
	cacheutil "github.com/bizshuk/yfin/utils/cache"
	"github.com/bizshuk/yfin/utils/httpx"
)

// MopsSummary is one market's summary report for one fiscal quarter.
type MopsSummary = model.MopsSummary

// MopsTable is one industry layout table of a MopsSummary.
type MopsTable = model.MopsTable

// MopsReports lists the supported report ids and their descriptions.
var MopsReports = mops.Reports

// MopsMarkets lists the supported MOPS market codes (sii, otc).
var MopsMarkets = mops.Markets

// MopsErrNoData marks a period MOPS has not published.
var MopsErrNoData = mops.ErrNoData

// ValidateMopsRequest checks report, market, Gregorian year and season.
func ValidateMopsRequest(report, market string, year, season int) error {
	return mops.ValidateRequest(report, market, year, season)
}

type mopsFetcher interface {
	FetchSummary(ctx context.Context, report, market string, year, season int) (*model.MopsSummary, error)
}

// MopsClient fetches MOPS summary reports.
type MopsClient struct {
	inner *mops.Client
}

// NewMopsClient builds the default MOPS client: 0.5 QPS, retries, a long
// per-request timeout for MOPS slow streaming, and
// gzip requested (MOPS truncates uncompressed summary pages).
func NewMopsClient() *MopsClient {
	hc := httpx.NewClient(&httpx.Config{
		Timeout:          300 * time.Second, // MOPS streams summary pages at ~8 KB/s (~60s per page)
		IdleTimeout:      90 * time.Second,
		MaxConnsPerHost:  2,
		MaxAttempts:      3,
		BackoffBaseMs:    2000,
		BackoffJitterMs:  1000,
		MaxDelayMs:       15000,
		QPS:              0.5,
		Burst:            1,
		CircuitWindow:    60 * time.Second,
		FailureThreshold: 5,
		ResetTimeout:     60 * time.Second,
		UserAgent:        twseUserAgent,
	})
	hc.Use(func(req *http.Request, _ *httpx.Meta) error {
		req.Header.Set("User-Agent", twseUserAgent)
		req.Header.Set("Accept-Encoding", "gzip")
		return nil
	})
	return &MopsClient{inner: mops.NewClient(hc, "")}
}

// NewMopsClientWithHTTP builds a MOPS client over a caller-supplied
// transport and base URL (tests point it at httptest).
func NewMopsClientWithHTTP(caller httpx.Caller, baseURL string) *MopsClient {
	return &MopsClient{inner: mops.NewClient(caller, baseURL)}
}

// FetchSummary downloads one report page for market, Gregorian year and season.
func (c *MopsClient) FetchSummary(ctx context.Context, report, market string, year, season int) (*MopsSummary, error) {
	return c.inner.FetchSummary(ctx, report, market, year, season)
}

// CachedMopsClient adds persistent read-through caching to MopsClient.
// Published quarters are immutable once filed; pass refresh=true to
// re-download a quarter still receiving late filings.
type CachedMopsClient struct {
	upstream mopsFetcher
	store    *cacheutil.JSONStore
	mu       sync.Mutex
}

// NewCachedMopsClient builds a cache-backed MOPS client rooted at rawRoot.
func NewCachedMopsClient(rawRoot string) (*CachedMopsClient, error) {
	return newCachedMopsClient(rawRoot, NewMopsClient())
}

func newCachedMopsClient(rawRoot string, upstream mopsFetcher) (*CachedMopsClient, error) {
	if upstream == nil {
		return nil, errors.New("facade: MOPS upstream is required")
	}
	store, err := cacheutil.NewJSONStore(rawRoot)
	if err != nil {
		return nil, err
	}
	return &CachedMopsClient{upstream: upstream, store: store}, nil
}

// MopsCachePath is the raw file path, relative to rawRoot, of one page.
func MopsCachePath(report, market string, year, season int) string {
	return filepath.Join("mops", report, fmt.Sprintf("%s_%04dQ%d.json", market, year, season))
}

// FetchSummary returns the cached page or downloads and persists it.
// No-data periods are not cached.
func (c *CachedMopsClient) FetchSummary(
	ctx context.Context,
	report, market string,
	year, season int,
	refresh bool,
) (*MopsSummary, error) {
	if err := mops.ValidateRequest(report, market, year, season); err != nil {
		return nil, err
	}
	path := MopsCachePath(report, market, year, season)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !refresh {
		var cached MopsSummary
		err := c.store.Read(path, &cached)
		if err == nil {
			return &cached, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	summary, err := c.upstream.FetchSummary(ctx, report, market, year, season)
	if err != nil {
		return nil, err
	}
	if err := c.store.Write(path, summary); err != nil {
		return nil, err
	}
	return summary, nil
}
