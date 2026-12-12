// tpex.go — the facade-owned TPEx client handle, its endpoint names and the
// row parsers downstream consumers need to read a cached sheet.
package facade

import (
	"context"
	"net/url"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/svc/tpex"
	"github.com/bizshuk/yfin/utils/httpx"
)

// TPEx endpoint names accepted by TpexClient.Dispatch.
const (
	TPEX_QUOTES        = tpex.QUOTES
	TPEX_INSTITUTIONAL = tpex.INSTITUTIONAL
	TPEX_MARGIN        = tpex.MARGIN
	TPEX_DAY_TRADE     = tpex.DAY_TRADE
)

// TpexErrNoData marks a holiday or a sheet that is not published yet.
var TpexErrNoData = tpex.ErrNoData

// TpexClient fetches TPEx daily after-market sheets.
type TpexClient struct {
	inner *tpex.Client
}

// NewTpexClient builds the default TPEx client (1 request per second).
func NewTpexClient() *TpexClient {
	hc := httpx.NewClient(&httpx.Config{
		Timeout:          60 * time.Second,
		IdleTimeout:      90 * time.Second,
		MaxConnsPerHost:  2,
		MaxAttempts:      3,
		BackoffBaseMs:    1000,
		BackoffJitterMs:  500,
		MaxDelayMs:       8000,
		QPS:              1.0,
		Burst:            1,
		CircuitWindow:    60 * time.Second,
		FailureThreshold: 5,
		ResetTimeout:     30 * time.Second,
		UserAgent:        twseUserAgent,
	})
	hc.Use(httpx.TWSEMiddleware(twseUserAgent))
	return NewTpexClientWithHTTP(hc, "")
}

// NewTpexClientWithHTTP builds a TPEx client over a caller-supplied transport
// and base URL (tests point it at httptest).
func NewTpexClientWithHTTP(caller httpx.Caller, baseURL string) *TpexClient {
	return &TpexClient{inner: tpex.NewClient(caller, baseURL)}
}

// Dispatch fetches endpoint for date (YYYYMMDD) as a model.TpexSheet. TPEx
// endpoints take no options.
func (c *TpexClient) Dispatch(ctx context.Context, endpoint, date string, _ url.Values) (any, error) {
	sheet, err := c.inner.Fetch(ctx, endpoint, date)
	if err != nil {
		return nil, err
	}
	return sheet, nil
}

// ParseTpexQuoteRow reads one TPEX_QUOTES row.
func ParseTpexQuoteRow(row []string) (model.ExchangeQuoteRow, error) { return tpex.ParseQuoteRow(row) }

// ParseTpexInstitutionalRow reads one TPEX_INSTITUTIONAL row.
func ParseTpexInstitutionalRow(row []string) (model.T86Row, error) {
	return tpex.ParseInstitutionalRow(row)
}

// ParseTpexMarginRow reads one TPEX_MARGIN row.
func ParseTpexMarginRow(row []string) (model.MI_MARGNRow, error) { return tpex.ParseMarginRow(row) }

// ParseTpexDayTradeRow reads one TPEX_DAY_TRADE row.
func ParseTpexDayTradeRow(row []string) (model.TWTB4URow, error) { return tpex.ParseDayTradeRow(row) }
