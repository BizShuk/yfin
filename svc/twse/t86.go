package twse

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/bizshuk/yfin/model"
)

// FetchT86 retrieves the three-institution daily buy/sell for `date`.
// selectType=ALL is always added by this fetcher.
func FetchT86(ctx context.Context, client *Client, date string, opts url.Values) (any, error) {
	if date == "" {
		return nil, fmt.Errorf("twse/T86: date is required")
	}
	q := url.Values{}
	q.Set("date", date)
	q.Set("selectType", "ALL")
	for k, vs := range opts {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	return FetchJSON[model.T86Response](ctx, client, "/fund/T86", q)
}

// ParseT86Row converts one raw `data` row into a typed T86Row. TWSE has
// published three layouts, told apart by column count:
//   - 12 (to 2014-11): foreign, trust, dealer net/buy/sell, total.
//   - 16 (2014-12 to 2017-12-15): dealer split into proprietary and hedge.
//   - 19 (from 2017-12-18): foreign split into investors and foreign dealers.
//
// Foreign sums investors and foreign dealers; dealer buy/sell sum
// proprietary and hedge; nets and total use the published subtotals.
func ParseT86Row(row []string) (model.T86Row, error) {
	n := func(i int) int64 { return ParseInt(row[i]) }
	out := model.T86Row{Code: row0(row), Name: rowName(row)}
	switch len(row) {
	case 12:
		out.ForeignBuy, out.ForeignSell, out.ForeignNet = n(2), n(3), n(4)
		out.TrustBuy, out.TrustSell, out.TrustNet = n(5), n(6), n(7)
		out.DealerNet, out.DealerBuy, out.DealerSell = n(8), n(9), n(10)
		out.TotalNet = n(11)
	case 16:
		out.ForeignBuy, out.ForeignSell, out.ForeignNet = n(2), n(3), n(4)
		out.TrustBuy, out.TrustSell, out.TrustNet = n(5), n(6), n(7)
		out.DealerNet = n(8)
		out.DealerBuy, out.DealerSell = n(9)+n(12), n(10)+n(13)
		out.TotalNet = n(15)
	case 19:
		out.ForeignBuy, out.ForeignSell, out.ForeignNet = n(2)+n(5), n(3)+n(6), n(4)+n(7)
		out.TrustBuy, out.TrustSell, out.TrustNet = n(8), n(9), n(10)
		out.DealerNet = n(11)
		out.DealerBuy, out.DealerSell = n(12)+n(15), n(13)+n(16)
		out.TotalNet = n(18)
	default:
		return model.T86Row{}, fmt.Errorf("T86: unknown layout: %d cols", len(row))
	}
	return out, nil
}

func row0(row []string) string {
	if len(row) == 0 {
		return ""
	}
	return strings.TrimSpace(row[0])
}

func rowName(row []string) string {
	if len(row) < 2 {
		return ""
	}
	return strings.TrimSpace(row[1])
}
