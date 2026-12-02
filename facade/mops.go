// mops.go — facade handle for MOPS 公開資訊觀測站 reports
// (t163sb04/t163sb05/t163sb20 summary pages and t164sb05 per-company cash flow
// JSON API). MopsClient fetches live; CachedMopsClient persists raw JSON files
// under <rawRoot>/mops/<report>/.
package facade

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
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

// MopsCashFlow is one company's MOPS t164sb05 cash flow statement.
type MopsCashFlow = model.MopsCashFlow

// MopsTitle is one column header entry in MopsCashFlow.Titles.
type MopsTitle = model.MopsTitle

// MopsReports lists the supported summary report ids and their descriptions.
var MopsReports = mops.Reports

// MopsStatementReports lists the supported per-company statement report ids.
var MopsStatementReports = mops.StatementReports

// MopsMarkets lists the supported MOPS market codes (sii, otc).
var MopsMarkets = mops.Markets

// MopsErrNoData marks a period MOPS has not published.
var MopsErrNoData = mops.ErrNoData

// ValidateMopsRequest checks summary report, market, Gregorian year and season.
func ValidateMopsRequest(report, market string, year, season int) error {
	return mops.ValidateRequest(report, market, year, season)
}

// ValidateMopsQuarter checks Gregorian year and season.
func ValidateMopsQuarter(year, season int) error {
	return mops.ValidateYearSeason(year, season)
}

// ValidateMopsCashFlowRequest checks companyID, Gregorian year and season.
func ValidateMopsCashFlowRequest(companyID string, year, season int) error {
	return mops.ValidateStatementRequest(companyID, year, season)
}

type mopsFetcher interface {
	FetchSummary(ctx context.Context, report, market string, year, season int) (*model.MopsSummary, error)
	FetchCashFlow(ctx context.Context, companyID string, year, season int) (*model.MopsCashFlow, error)
}

// MopsClient fetches MOPS summary and per-company statement reports.
type MopsClient struct {
	inner     *mops.Client
	statement *mops.Client
}

func newMopsHTTPClient(
	timeout time.Duration,
	qps float64,
	backoffBaseMs, backoffJitterMs, maxDelayMs int,
	resetTimeout time.Duration,
) *httpx.Client {
	hc := httpx.NewClient(&httpx.Config{
		Timeout:          timeout,
		IdleTimeout:      90 * time.Second,
		MaxConnsPerHost:  2,
		MaxAttempts:      3,
		BackoffBaseMs:    backoffBaseMs,
		BackoffJitterMs:  backoffJitterMs,
		MaxDelayMs:       maxDelayMs,
		QPS:              qps,
		Burst:            1,
		CircuitWindow:    60 * time.Second,
		FailureThreshold: 5,
		ResetTimeout:     resetTimeout,
		UserAgent:        twseUserAgent,
	})
	hc.Use(func(req *http.Request, _ *httpx.Meta) error {
		req.Header.Set("User-Agent", twseUserAgent)
		req.Header.Set("Accept-Encoding", "gzip")
		return nil
	})
	return hc
}

// NewMopsClient builds the default MOPS client with separate HTTP profiles:
// - summary pages (mopsov.twse.com.tw): 0.5 QPS, 300s timeout for ~8 KB/s streaming
// - statement JSON API (mops.twse.com.tw): 2 QPS, 30s timeout for ~0.35s responses
func NewMopsClient() *MopsClient {
	summaryHC := newMopsHTTPClient(300*time.Second, 0.5, 2000, 1000, 15000, 60*time.Second)
	stmtHC := newMopsHTTPClient(30*time.Second, 2.0, 500, 300, 5000, 30*time.Second)
	return &MopsClient{
		inner:     mops.NewClient(summaryHC, ""),
		statement: mops.NewStatementClient(stmtHC, ""),
	}
}

// NewMopsClientWithHTTP builds a MOPS client over a caller-supplied
// transport and base URL (tests point it at httptest).
func NewMopsClientWithHTTP(caller httpx.Caller, baseURL string) *MopsClient {
	c := mops.NewClient(caller, baseURL)
	return &MopsClient{inner: c, statement: c}
}

// FetchSummary downloads one report page for market, Gregorian year and season.
func (c *MopsClient) FetchSummary(ctx context.Context, report, market string, year, season int) (*MopsSummary, error) {
	return c.inner.FetchSummary(ctx, report, market, year, season)
}

// FetchCashFlow downloads one company's t164sb05 cash flow statement for
// Gregorian year and season.
func (c *MopsClient) FetchCashFlow(ctx context.Context, companyID string, year, season int) (*MopsCashFlow, error) {
	return c.statement.FetchCashFlow(ctx, companyID, year, season)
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

// MopsCashFlowCachePath is the raw file path, relative to rawRoot, of one
// company's t164sb05 cash flow statement.
func MopsCashFlowCachePath(companyID string, year, season int) string {
	return filepath.Join("mops", "t164sb05", fmt.Sprintf("%s_%04dQ%d.json", strings.TrimSpace(companyID), year, season))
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

// FetchCashFlow returns the cached t164sb05 statement for one company or
// downloads and persists it. No-data responses are not cached.
func (c *CachedMopsClient) FetchCashFlow(
	ctx context.Context,
	companyID string,
	year, season int,
	refresh bool,
) (*MopsCashFlow, error) {
	companyID = strings.TrimSpace(companyID)
	if err := mops.ValidateStatementRequest(companyID, year, season); err != nil {
		return nil, err
	}
	if _, err := safeCacheComponent(companyID); err != nil {
		return nil, err
	}
	path := MopsCashFlowCachePath(companyID, year, season)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !refresh {
		var cached MopsCashFlow
		err := c.store.Read(path, &cached)
		if err == nil {
			return &cached, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	cf, err := c.upstream.FetchCashFlow(ctx, companyID, year, season)
	if err != nil {
		return nil, err
	}
	if err := c.store.Write(path, cf); err != nil {
		return nil, err
	}
	return cf, nil
}
