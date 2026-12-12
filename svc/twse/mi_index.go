package twse

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/bizshuk/yfin/model"
)

// FetchMI_INDEX retrieves the daily market index close for `date`.
// `type` defaults to ALL; `opts` may replace it.
func FetchMI_INDEX(ctx context.Context, client *Client, date string, opts url.Values) (any, error) {
	if date == "" {
		return nil, fmt.Errorf("twse/MI_INDEX: date is required")
	}
	q := queryWithDefaults(date, map[string]string{"type": "ALL"}, opts)
	return FetchJSON[model.MI_INDEXResponse](ctx, client, "/afterTrading/MI_INDEX", q)
}

// MIIndexQuoteRows returns the per-security quote sheet of a MI_INDEX
// response (request type=ALLBUT0999 for every security except warrants).
func MIIndexQuoteRows(response model.MI_INDEXResponse) ([]model.ExchangeQuoteRow, error) {
	for _, table := range response.Tables {
		if len(table.Fields) < 5 || table.Fields[0] != "證券代號" || table.Fields[4] != "成交金額" {
			continue
		}
		rows := make([]model.ExchangeQuoteRow, len(table.Data))
		for i, row := range table.Data {
			if len(row) < 5 {
				return nil, fmt.Errorf("MI_INDEX: quote row %d too short: %d cols", i, len(row))
			}
			rows[i] = model.ExchangeQuoteRow{
				Code:         strings.TrimSpace(row[0]),
				Name:         strings.TrimSpace(row[1]),
				Volume:       ParseInt(row[2]),
				Transactions: ParseInt(row[3]),
				Amount:       ParseInt(row[4]),
			}
		}
		return rows, nil
	}
	return nil, ErrNoData
}

// ParseMIIndexRow converts one raw `data` row into a typed model.MIIndexRow.
func ParseMIIndexRow(row []string) (model.MIIndexRow, error) {
	if len(row) < 4 {
		return model.MIIndexRow{}, fmt.Errorf("MI_INDEX: row too short: %d cols", len(row))
	}
	return model.MIIndexRow{
		IndexName: strings.TrimSpace(row[0]),
		Close:     ParseFloat(row[1]),
		Change:    ParseFloat(row[2]),
		ChangePct: ParsePercent(row[3]),
	}, nil
}
