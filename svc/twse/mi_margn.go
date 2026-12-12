package twse

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/bizshuk/yfin/model"
)

// FetchMI_MARGN retrieves the margin trading balance for `date`. Data holds
// one row per security; the market-total sheet stays in Tables.
func FetchMI_MARGN(ctx context.Context, client *Client, date string, opts url.Values) (any, error) {
	if date == "" {
		return nil, fmt.Errorf("twse/MI_MARGN: date is required")
	}
	q := queryWithDefaults(date, map[string]string{"selectType": "ALL"}, opts)
	response, err := FetchJSON[model.MI_MARGNResponse](ctx, client, "/marginTrading/MI_MARGN", q)
	if err != nil {
		return nil, err
	}
	if response.Tables, err = promoteTable(&response.Response, response.Tables, "代號"); err != nil {
		return nil, err
	}
	return response, nil
}

// ParseMI_MARGNRow converts one raw `data` row into a typed MI_MARGNRow.
func ParseMI_MARGNRow(row []string) (model.MI_MARGNRow, error) {
	if len(row) < 16 {
		return model.MI_MARGNRow{}, fmt.Errorf("MI_MARGN: row too short: %d cols", len(row))
	}
	return model.MI_MARGNRow{
		Code:              strings.TrimSpace(row[0]),
		Name:              strings.TrimSpace(row[1]),
		MarginBuy:         ParseInt(row[2]),
		MarginSell:        ParseInt(row[3]),
		MarginRepay:       ParseInt(row[4]),
		MarginPrevBalance: ParseInt(row[5]),
		MarginBalance:     ParseInt(row[6]),
		MarginLimit:       ParseInt(row[7]),
		ShortBuy:          ParseInt(row[8]),
		ShortSell:         ParseInt(row[9]),
		ShortRepay:        ParseInt(row[10]),
		ShortPrevBalance:  ParseInt(row[11]),
		ShortBalance:      ParseInt(row[12]),
		ShortLimit:        ParseInt(row[13]),
		Offset:            ParseInt(row[14]),
		Note:              strings.TrimSpace(row[15]),
	}, nil
}
