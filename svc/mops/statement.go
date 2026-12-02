// statement.go — MOPS individual company financial statement JSON API
// (mops.twse.com.tw/mops/api/t164sb05) fetch + decode. Returns raw YTD
// reportList strings, titles and reportType; consumers own parsing.
package mops

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	gohttp "github.com/bizshuk/gosdk/v2/http"
	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/utils/httpx"
)

// StatementBaseURL is the MOPS JSON API endpoint base URL.
const StatementBaseURL = "https://mops.twse.com.tw/mops/api"

// StatementReports lists per-company statement report ids supported by this package.
var StatementReports = map[string]string{
	"t164sb05": "個別公司現金流量表 (cash flow statement)",
}

// HTTPDoer executes an HTTP request (satisfied by *httpx.Client).
type HTTPDoer interface {
	Do(ctx context.Context, req *http.Request) (*http.Response, error)
}

// NewStatementClient returns a Client targeting baseURL ("" = StatementBaseURL)
// for individual company statement JSON POST requests.
func NewStatementClient(doer HTTPDoer, baseURL string) *Client {
	if baseURL == "" {
		baseURL = StatementBaseURL
	}
	c := &Client{doer: doer, baseURL: strings.TrimRight(baseURL, "/")}
	if caller, ok := doer.(httpx.Caller); ok {
		c.caller = caller
	}
	return c
}

// ValidateStatementRequest checks companyID, Gregorian year and season.
func ValidateStatementRequest(companyID string, year, season int) error {
	if strings.TrimSpace(companyID) == "" {
		return fmt.Errorf("mops: company id is required")
	}
	return ValidateYearSeason(year, season)
}

type cashFlowRequest struct {
	CompanyID           string `json:"companyId"`
	DataType            string `json:"dataType"`
	Season              string `json:"season"`
	Year                string `json:"year"`
	SubsidiaryCompanyID string `json:"subsidiaryCompanyId"`
}

type cashFlowEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Result  *cashFlowResult `json:"result"`
}

type cashFlowResult struct {
	ReportType string            `json:"reportType"`
	Year       string            `json:"year"`
	Season     string            `json:"season"`
	Titles     []model.MopsTitle `json:"titles"`
	ReportList [][]string        `json:"reportList"`
}

// FetchCashFlow downloads and decodes one company's t164sb05 cash flow statement
// for the given Gregorian year and season.
func (c *Client) FetchCashFlow(
	ctx context.Context,
	companyID string,
	year, season int,
) (*model.MopsCashFlow, error) {
	companyID = strings.TrimSpace(companyID)
	if err := ValidateStatementRequest(companyID, year, season); err != nil {
		return nil, err
	}
	if c.doer == nil {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: HTTP doer is required", companyID, year, season)
	}

	payload, err := json.Marshal(cashFlowRequest{
		CompanyID:           companyID,
		DataType:            "2",
		Season:              strconv.Itoa(season),
		Year:                strconv.Itoa(year - rocYearOffset),
		SubsidiaryCompanyID: "",
	})
	if err != nil {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: encode request: %w", companyID, year, season, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/t164sb05", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: create request: %w", companyID, year, season, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")

	resp, err := c.doer.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: %w", companyID, year, season, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		_ = resp.Body.Close()
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: status %d: %s",
			companyID, year, season, resp.StatusCode, strings.TrimSpace(string(snippet)))
	}

	body, err := gohttp.ReadBody(resp)
	if err != nil {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: %w", companyID, year, season, err)
	}
	return ParseCashFlow(companyID, year, season, body)
}

// ParseCashFlow decodes a MOPS t164sb05 JSON response body into model.MopsCashFlow.
func ParseCashFlow(companyID string, year, season int, body []byte) (*model.MopsCashFlow, error) {
	var env cashFlowEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: decode json: %w", companyID, year, season, err)
	}
	if env.Code == 406 || strings.Contains(env.Message, "查無") {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: %w", companyID, year, season, ErrNoData)
	}
	if env.Code != 200 {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: api code %d: %s", companyID, year, season, env.Code, env.Message)
	}
	if env.Result == nil || len(env.Result.ReportList) == 0 {
		return nil, fmt.Errorf("mops: t164sb05 %s %dQ%d: %w", companyID, year, season, ErrNoData)
	}
	return &model.MopsCashFlow{
		CompanyID:  companyID,
		Year:       year,
		Season:     season,
		ReportType: env.Result.ReportType,
		Titles:     env.Result.Titles,
		ReportList: env.Result.ReportList,
	}, nil
}
