// Parses Yahoo `finance.yahoo.com/calendar/earnings` HTML into yfinance-style rows. Capacity: 1 constant URL + `EarningsDateRow` + `ParseEarningsDatesHTML` (table parser, symbol filter, nullable cells, "no results" page -> empty rows, US-Eastern earnings timestamp -> RFC3339) + `FetchEarningsDates`; 7 internal helpers (`collectRows`, `extractText`, `normalizeHeader`, `getCell`, `parseCellFloat`, `parseEarningsDate`).
package yahoo

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// EarningsDateRow mirrors yfinance's earnings_dates DataFrame columns.
// Date is the scheduled or reported earnings timestamp in RFC3339 with the
// US-Eastern offset Yahoo displays (for example 2026-11-04T17:00:00-05:00).
type EarningsDateRow struct {
	Date        string   `json:"date"`
	EPSEstimate *float64 `json:"eps_estimate,omitempty"`
	ReportedEPS *float64 `json:"reported_eps,omitempty"`
	SurprisePct *float64 `json:"surprise_pct,omitempty"`
}

const earningsCalendarURL = "https://finance.yahoo.com/calendar/earnings"

// earningsNoResultsMarker is the text Yahoo renders instead of the table for a
// symbol without analyst coverage; that page is a valid empty result.
const earningsNoResultsMarker = "We couldn't find any results"

// ParseEarningsDatesHTML extracts earnings rows for `symbol` from the Yahoo
// calendar/earnings HTML page. It is the table-row parser only (no network).
func ParseEarningsDatesHTML(body []byte, symbol string) ([]EarningsDateRow, error) {
	doc, err := html.Parse(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	rows := collectRows(doc)
	if len(rows) < 2 { // header + at least one data row
		if strings.Contains(string(body), earningsNoResultsMarker) {
			return []EarningsDateRow{}, nil
		}
		return nil, fmt.Errorf("earnings-dates: no rows found")
	}
	header := normalizeHeader(rows[0])
	idx := map[string]int{}
	for i, h := range header {
		idx[h] = i
	}
	out := []EarningsDateRow{}
	for _, r := range rows[1:] {
		if len(r) < len(header) {
			continue
		}
		// Filter by symbol (case-insensitive)
		if sym := strings.ToUpper(strings.TrimSpace(getCell(r, idx, "symbol"))); sym != "" && sym != strings.ToUpper(symbol) {
			continue
		}
		row := EarningsDateRow{
			EPSEstimate: parseCellFloat(getCell(r, idx, "epsestimate")),
			ReportedEPS: parseCellFloat(getCell(r, idx, "reportedeps")),
			SurprisePct: parseCellFloat(getCell(r, idx, "surprise(%)")),
		}
		date, err := parseEarningsDate(getCell(r, idx, "earningsdate"))
		if err != nil {
			return nil, fmt.Errorf("earnings-dates %s: %w", symbol, err)
		}
		row.Date = date
		out = append(out, row)
	}
	return out, nil
}

func collectRows(n *html.Node) [][]string {
	var rows [][]string
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "tr") {
			var cells []string
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && (strings.EqualFold(c.Data, "td") || strings.EqualFold(c.Data, "th")) {
					cells = append(cells, extractText(c))
				}
			}
			if len(cells) > 0 {
				rows = append(rows, cells)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return rows
}

func extractText(n *html.Node) string {
	var sb strings.Builder
	var walk func(*html.Node)
	walk = func(m *html.Node) {
		if m.Type == html.TextNode {
			sb.WriteString(m.Data)
		}
		for c := m.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(sb.String())
}

// normalizeHeader lowercases header cells and drops all whitespace so
// "Surprise (%)" and "Earnings Date" match "surprise(%)" and "earningsdate".
func normalizeHeader(row []string) []string {
	out := make([]string, len(row))
	for i, h := range row {
		out[i] = strings.ToLower(strings.Join(strings.Fields(h), ""))
	}
	return out
}

// earningsDateZones maps the US-Eastern abbreviations Yahoo prints to fixed
// offsets, so parsing needs no tzdata in minimal containers.
var earningsDateZones = map[string]*time.Location{
	"EST": time.FixedZone("EST", -5*60*60),
	"EDT": time.FixedZone("EDT", -4*60*60),
}

// parseEarningsDate converts Yahoo's "November 4, 2026 at 5 PM EST" cell into
// RFC3339. An empty cell stays empty; any other layout is an error.
func parseEarningsDate(cell string) (string, error) {
	cell = strings.TrimSpace(cell)
	if cell == "" {
		return "", nil
	}
	cut := strings.LastIndex(cell, " ")
	if cut < 0 {
		return "", fmt.Errorf("unrecognized earnings date %q", cell)
	}
	loc, ok := earningsDateZones[cell[cut+1:]]
	if !ok {
		return "", fmt.Errorf("unrecognized earnings date zone %q", cell)
	}
	local := cell[:cut]
	for _, layout := range []string{"January 2, 2006 at 3 PM", "January 2, 2006 at 3:04 PM"} {
		if t, err := time.ParseInLocation(layout, local, loc); err == nil {
			return t.Format(time.RFC3339), nil
		}
	}
	return "", fmt.Errorf("unrecognized earnings date %q", cell)
}

func getCell(row []string, idx map[string]int, key string) string {
	i, ok := idx[key]
	if !ok || i >= len(row) {
		return ""
	}
	return row[i]
}

func parseCellFloat(s string) *float64 {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "N/A" {
		return nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &v
}

// FetchEarningsDates scrapes the Yahoo calendar/earnings HTML page for `symbol`.
func (c *Client) FetchEarningsDates(ctx context.Context, symbol string) ([]EarningsDateRow, error) {
	u := earningsCalendarURL + "?symbol=" + symbol
	ctx = circuitContext(ctx, circuitGroupWeb)
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(ctx, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	return ParseEarningsDatesHTML(body, symbol)
}
