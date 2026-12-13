// rows.go — TPEx row parsers. Each maps onto the row type of the TWSE
// endpoint that publishes the same facts, so consumers treat both exchanges
// alike. Column order differs from TWSE.
package tpex

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/bizshuk/yfin/model"
)

func checkColumns(name string, row []string) error {
	if want := endpoints[name].columns; len(row) < want {
		return fmt.Errorf("tpex/%s: row too short: %d cols, want %d", name, len(row), want)
	}
	return nil
}

// ParseQuoteRow reads one QUOTES row.
func ParseQuoteRow(row []string) (model.ExchangeQuoteRow, error) {
	if err := checkColumns(QUOTES, row); err != nil {
		return model.ExchangeQuoteRow{}, err
	}
	return model.ExchangeQuoteRow{
		Code:         strings.TrimSpace(row[0]),
		Name:         strings.TrimSpace(row[1]),
		Volume:       parseInt(row[7]),
		Amount:       parseInt(row[8]),
		Transactions: parseInt(row[9]),
	}, nil
}

// INSTITUTIONAL layouts: before 2018-01-15 TPEx published 16 columns (one
// foreign group, dealer subtotal first); since then 24 columns (foreign
// investors and foreign dealers split, published subtotals per group).
const (
	INSTITUTIONAL_LEGACY_COLUMNS = 16
	INSTITUTIONAL_COLUMNS        = 24
)

// ParseInstitutionalRow reads one INSTITUTIONAL row in either layout. Foreign
// includes foreign dealers; dealer buy/sell sum proprietary and hedge.
func ParseInstitutionalRow(row []string) (model.T86Row, error) {
	n := func(i int) int64 { return parseInt(row[i]) }
	out := model.T86Row{}
	switch {
	case len(row) >= INSTITUTIONAL_COLUMNS:
		out.ForeignBuy, out.ForeignSell, out.ForeignNet = n(8), n(9), n(10)
		out.TrustBuy, out.TrustSell, out.TrustNet = n(11), n(12), n(13)
		out.DealerBuy, out.DealerSell, out.DealerNet = n(20), n(21), n(22)
		out.TotalNet = n(23)
	case len(row) >= INSTITUTIONAL_LEGACY_COLUMNS:
		out.ForeignBuy, out.ForeignSell, out.ForeignNet = n(2), n(3), n(4)
		out.TrustBuy, out.TrustSell, out.TrustNet = n(5), n(6), n(7)
		out.DealerNet = n(8)
		out.DealerBuy, out.DealerSell = n(9)+n(12), n(10)+n(13)
		out.TotalNet = n(15)
	default:
		return model.T86Row{}, fmt.Errorf("tpex/%s: row too short: %d cols, want %d or %d",
			INSTITUTIONAL, len(row), INSTITUTIONAL_LEGACY_COLUMNS, INSTITUTIONAL_COLUMNS)
	}
	out.Code, out.Name = strings.TrimSpace(row[0]), strings.TrimSpace(row[1])
	return out, nil
}

// ParseMarginRow reads one MARGIN row. TPEx lists the previous balance first
// and short sells before short buys.
func ParseMarginRow(row []string) (model.MI_MARGNRow, error) {
	if err := checkColumns(MARGIN, row); err != nil {
		return model.MI_MARGNRow{}, err
	}
	return model.MI_MARGNRow{
		Code:              strings.TrimSpace(row[0]),
		Name:              strings.TrimSpace(row[1]),
		MarginPrevBalance: parseInt(row[2]),
		MarginBuy:         parseInt(row[3]),
		MarginSell:        parseInt(row[4]),
		MarginRepay:       parseInt(row[5]),
		MarginBalance:     parseInt(row[6]),
		MarginLimit:       parseInt(row[9]),
		ShortPrevBalance:  parseInt(row[10]),
		ShortSell:         parseInt(row[11]),
		ShortBuy:          parseInt(row[12]),
		ShortRepay:        parseInt(row[13]),
		ShortBalance:      parseInt(row[14]),
		ShortLimit:        parseInt(row[17]),
		Offset:            parseInt(row[18]),
		Note:              strings.TrimSpace(row[19]),
	}, nil
}

// ParseDayTradeRow reads one DAY_TRADE row.
func ParseDayTradeRow(row []string) (model.TWTB4URow, error) {
	if err := checkColumns(DAY_TRADE, row); err != nil {
		return model.TWTB4URow{}, err
	}
	return model.TWTB4URow{
		Code:        strings.TrimSpace(row[0]),
		Name:        strings.TrimSpace(row[1]),
		SuspendNote: strings.TrimSpace(row[2]),
		TradeShares: parseInt(row[3]),
		BuyAmount:   parseInt(row[4]),
		SellAmount:  parseInt(row[5]),
	}, nil
}

// parseInt reads a comma-grouped integer; blanks and dashes are 0.
func parseInt(cell string) int64 {
	value, _ := strconv.ParseInt(strings.ReplaceAll(strings.TrimSpace(cell), ",", ""), 10, 64)
	return value
}
