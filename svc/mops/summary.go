// summary.go — MOPS 彙總報表 (mopsov.twse.com.tw/mops/web/ajax_<report>)
// fetch + HTML table parsing. One request returns one market's companies
// for one fiscal quarter, split into one table per industry layout.
package mops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/utils/httpx"
	"golang.org/x/net/html"
)

// BaseURL is the legacy MOPS site serving the summary reports.
const BaseURL = "https://mopsov.twse.com.tw/mops/web"

const rocYearOffset = 1911

// Summary reports this package fetches, keyed by MOPS report id.
var Reports = map[string]string{
	"t163sb04": "綜合損益表彙總 (income)",
	"t163sb05": "資產負債表彙總 (balance)",
	"t163sb20": "現金流量表彙總 (cash flow)",
}

// Markets maps the MOPS market code (TYPEK) to its description.
var Markets = map[string]string{
	"sii": "上市 (TWSE)",
	"otc": "上櫃 (TPEx)",
}

var (
	// ErrNoData is returned when MOPS answers 查詢無資料.
	ErrNoData = errors.New("mops: no data for requested period")
	// ErrTruncated is returned when the page ends before </html>.
	ErrTruncated = errors.New("mops: truncated response")
)

// Client fetches MOPS summary and statement reports through an httpx transport.
// Callers must send Accept-Encoding: gzip; MOPS cuts uncompressed pages short.
type Client struct {
	caller  httpx.Caller
	doer    HTTPDoer
	baseURL string
}

// NewClient returns a Client targeting baseURL ("" = BaseURL).
func NewClient(caller httpx.Caller, baseURL string) *Client {
	if baseURL == "" {
		baseURL = BaseURL
	}
	c := &Client{caller: caller, baseURL: strings.TrimRight(baseURL, "/")}
	if doer, ok := caller.(HTTPDoer); ok {
		c.doer = doer
	}
	return c
}

// ValidateYearSeason checks that year is Gregorian (> 1911) and season is 1-4.
func ValidateYearSeason(year, season int) error {
	if year <= rocYearOffset {
		return fmt.Errorf("mops: year %d must be Gregorian", year)
	}
	if season < 1 || season > 4 {
		return fmt.Errorf("mops: season %d must be 1-4", season)
	}
	return nil
}

// ValidateRequest checks summary report, market, Gregorian year and season.
func ValidateRequest(report, market string, year, season int) error {
	if _, ok := Reports[report]; !ok {
		return fmt.Errorf("mops: unknown report %q", report)
	}
	if _, ok := Markets[market]; !ok {
		return fmt.Errorf("mops: unknown market %q (sii or otc)", market)
	}
	return ValidateYearSeason(year, season)
}

// FetchSummary downloads and parses one summary report page.
func (c *Client) FetchSummary(
	ctx context.Context,
	report, market string,
	year, season int,
) (*model.MopsSummary, error) {
	if err := ValidateRequest(report, market, year, season); err != nil {
		return nil, err
	}
	query := url.Values{
		"encodeURIComponent": {"1"},
		"step":               {"1"},
		"firstin":            {"1"},
		"off":                {"1"},
		"isQuery":            {"Y"},
		"TYPEK":              {market},
		"year":               {strconv.Itoa(year - rocYearOffset)},
		"season":             {fmt.Sprintf("%02d", season)},
	}
	body, _, err := c.caller.Get(ctx, c.baseURL+"/ajax_"+report, query)
	if err != nil {
		return nil, fmt.Errorf("mops: %s %s %dQ%d: %w", report, market, year, season, err)
	}
	tables, err := ParseSummary(body)
	if err != nil {
		return nil, fmt.Errorf("mops: %s %s %dQ%d: %w", report, market, year, season, err)
	}
	return &model.MopsSummary{Report: report, Market: market, Year: year, Season: season, Tables: tables}, nil
}

// ParseSummary extracts every `hasBorder` table: its header row becomes
// Columns, every later row with cells becomes one Rows entry.
func ParseSummary(body []byte) ([]model.MopsTable, error) {
	if !bytes.Contains(body, []byte("</html>")) {
		return nil, ErrTruncated
	}
	if bytes.Contains(body, []byte("查詢無資料")) {
		return nil, ErrNoData
	}
	root, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse html: %w", err)
	}
	var tables []model.MopsTable
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "table" && hasClass(node, "hasBorder") {
			if table, ok := parseTable(node); ok {
				tables = append(tables, table)
			}
			return
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if len(tables) == 0 {
		return nil, ErrNoData
	}
	return tables, nil
}

func parseTable(table *html.Node) (model.MopsTable, bool) {
	var out model.MopsTable
	for _, row := range descendants(table, "tr") {
		headers := children(row, "th")
		if len(headers) > 0 {
			if out.Columns == nil {
				for _, cell := range headers {
					out.Columns = append(out.Columns, text(cell))
				}
			}
			continue
		}
		cells := children(row, "td")
		if len(cells) == 0 {
			continue
		}
		values := make([]string, len(cells))
		for i, cell := range cells {
			values[i] = text(cell)
		}
		out.Rows = append(out.Rows, values)
	}
	return out, len(out.Columns) > 0
}

func hasClass(node *html.Node, class string) bool {
	for _, attr := range node.Attr {
		if attr.Key == "class" && strings.Contains(" "+attr.Val+" ", " "+class+" ") {
			return true
		}
	}
	return false
}

func descendants(node *html.Node, tag string) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			if child.Type == html.ElementNode && child.Data == tag {
				out = append(out, child)
				continue
			}
			walk(child)
		}
	}
	walk(node)
	return out
}

func children(node *html.Node, tag string) []*html.Node {
	var out []*html.Node
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == tag {
			out = append(out, child)
		}
	}
	return out
}

// text joins a cell's text nodes without separators, so 公司<br>代號
// becomes 公司代號, and trims surrounding whitespace.
func text(node *html.Node) string {
	var builder strings.Builder
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			builder.WriteString(current.Data)
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return strings.TrimSpace(strings.ReplaceAll(builder.String(), " ", " "))
}
