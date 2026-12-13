// Package tpex fetches Taipei Exchange (證券櫃檯買賣中心) daily after-market
// sheets. Every endpoint answers one session with a `tables` envelope.
package tpex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/utils/httpx"
)

// BaseURL is the TPEx site API root.
const BaseURL = "https://www.tpex.org.tw/www/zh-tw"

// Endpoint names accepted by Client.Fetch.
const (
	QUOTES        = "QUOTES"        // 上櫃股票每日收盤行情
	INSTITUTIONAL = "INSTITUTIONAL" // 三大法人買賣明細
	MARGIN        = "MARGIN"        // 融資融券餘額
	DAY_TRADE     = "DAY_TRADE"     // 現股當沖交易統計
)

// ErrNoData marks a session TPEx has no rows for: a holiday, or a sheet that
// is not published yet.
var ErrNoData = errors.New("tpex: no data for requested date")

type endpoint struct {
	path      string
	query     map[string]string
	codeField string
	columns   int
}

var endpoints = map[string]endpoint{
	QUOTES:        {"/afterTrading/otc", map[string]string{"type": "EW"}, "代號", 10},
	INSTITUTIONAL: {"/insti/dailyTrade", map[string]string{"type": "Daily", "sect": "EW"}, "代號", INSTITUTIONAL_LEGACY_COLUMNS},
	MARGIN:        {"/margin/balance", nil, "代號", 20},
	DAY_TRADE:     {"/intraday/stat", map[string]string{"type": "Daily"}, "證券代號", 6},
}

// Client is a TPEx-scoped HTTP client.
type Client struct {
	caller  httpx.Caller
	baseURL string
}

// NewClient returns a client over caller; an empty baseURL means BaseURL.
func NewClient(caller httpx.Caller, baseURL string) *Client {
	if baseURL == "" {
		baseURL = BaseURL
	}
	return &Client{caller: caller, baseURL: baseURL}
}

// Fetch downloads one endpoint for date (YYYYMMDD) and returns the
// per-security sheet. It fails when TPEx answers for another date.
func (c *Client) Fetch(ctx context.Context, name, date string) (model.TpexSheet, error) {
	ep, ok := endpoints[name]
	if !ok {
		return model.TpexSheet{}, fmt.Errorf("tpex: unknown endpoint %q", name)
	}
	session, err := time.Parse("20060102", date)
	if err != nil {
		return model.TpexSheet{}, fmt.Errorf("tpex/%s: bad date %q: %w", name, date, err)
	}
	q := url.Values{"date": {session.Format("2006/01/02")}, "response": {"json"}}
	for key, value := range ep.query {
		q.Set(key, value)
	}
	body, _, err := c.caller.Get(ctx, c.baseURL+ep.path, q)
	if err != nil {
		return model.TpexSheet{}, fmt.Errorf("tpex/%s: request failed: %w", name, err)
	}
	var envelope struct {
		Stat   string        `json:"stat"`
		Date   string        `json:"date"`
		Tables []model.Table `json:"tables"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return model.TpexSheet{}, fmt.Errorf("tpex/%s: decode json: %w", name, err)
	}
	if !strings.EqualFold(envelope.Stat, "ok") {
		return model.TpexSheet{}, fmt.Errorf("tpex/%s: %s", name, envelope.Stat)
	}
	if envelope.Date != date {
		return model.TpexSheet{}, fmt.Errorf("tpex/%s: requested %s, got %s", name, date, envelope.Date)
	}
	for _, table := range envelope.Tables {
		if len(table.Data) == 0 || !slices.ContainsFunc(table.Fields, func(field string) bool {
			return strings.TrimSpace(field) == ep.codeField
		}) {
			continue
		}
		if len(table.Fields) < ep.columns {
			return model.TpexSheet{}, fmt.Errorf("tpex/%s: sheet has %d columns, want %d", name, len(table.Fields), ep.columns)
		}
		return model.TpexSheet{Endpoint: name, Date: date, Fields: table.Fields, Data: table.Data}, nil
	}
	return model.TpexSheet{}, ErrNoData
}
