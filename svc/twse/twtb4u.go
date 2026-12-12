package twse

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/bizshuk/yfin/model"
)

// FetchTWTB4U retrieves the daily day-trade targets and statistics for
// `date`. Data holds one row per security; the market-total sheet stays in
// Tables. On a closed day, or before the statistics are out, TWSE answers with
// a three-column list of eligible securities; that is ErrNoData.
func FetchTWTB4U(ctx context.Context, client *Client, date string, opts url.Values) (any, error) {
	if date == "" {
		return nil, fmt.Errorf("twse/TWTB4U: date is required")
	}
	q := queryWithDefaults(date, map[string]string{"selectType": "All"}, opts)
	response, err := FetchJSON[model.TWTB4UResponse](ctx, client, "/dayTrading/TWTB4U", q)
	if err != nil {
		return nil, err
	}
	if response.Tables, err = promoteTable(&response.Response, response.Tables, "當日沖銷交易成交股數"); err != nil {
		return nil, err
	}
	return response, nil
}

// ParseTWTB4URow converts one raw `data` row into a typed TWTB4URow.
func ParseTWTB4URow(row []string) (model.TWTB4URow, error) {
	if len(row) < 6 {
		return model.TWTB4URow{}, fmt.Errorf("TWTB4U: row too short: %d cols", len(row))
	}
	return model.TWTB4URow{
		Code:        strings.TrimSpace(row[0]),
		Name:        strings.TrimSpace(row[1]),
		SuspendNote: strings.TrimSpace(row[2]),
		TradeShares: ParseInt(row[3]),
		BuyAmount:   ParseInt(row[4]),
		SellAmount:  ParseInt(row[5]),
	}, nil
}
