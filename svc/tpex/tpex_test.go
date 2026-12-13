package tpex

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/utils/httpx"
	"github.com/stretchr/testify/require"
)

func serve(t *testing.T, body []byte, request **http.Request) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if request != nil {
			*request = r
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return NewClient(httpx.NewClient(&httpx.Config{MaxAttempts: 1, QPS: 1000, Burst: 1000}), srv.URL)
}

// sheet fetches the trimmed live response of endpoint for 2026-12-10.
func sheet(t *testing.T, endpoint, path string) model.TpexSheet {
	t.Helper()
	body, err := os.ReadFile("testdata/" + endpoint + ".json")
	require.NoError(t, err)
	var request *http.Request
	got, err := serve(t, body, &request).Fetch(context.Background(), endpoint, "20261210")
	require.NoError(t, err)
	require.Equal(t, path, request.URL.Path)
	require.Equal(t, "2026/12/10", request.URL.Query().Get("date"))
	require.Len(t, got.Data, 2)
	require.Equal(t, "3105", got.Data[0][0])
	return got
}

func TestQuotes(t *testing.T) {
	row, err := ParseQuoteRow(sheet(t, QUOTES, "/afterTrading/otc").Data[0])
	require.NoError(t, err)
	require.Equal(t, model.ExchangeQuoteRow{
		Code: "3105", Name: "穩懋", Volume: 39119000, Transactions: 28438, Amount: 22439311000,
	}, row)
}

func TestInstitutional(t *testing.T) {
	row, err := ParseInstitutionalRow(sheet(t, INSTITUTIONAL, "/insti/dailyTrade").Data[0])
	require.NoError(t, err)
	require.Equal(t, model.T86Row{
		Code: "3105", Name: "穩懋",
		ForeignBuy: 9798031, ForeignSell: 14469628, ForeignNet: -4671597,
		TrustBuy: 2934000, TrustSell: 27000, TrustNet: 2907000,
		DealerBuy: 578748, DealerSell: 598262, DealerNet: -19514,
		TotalNet: -1784111,
	}, row)
	require.Equal(t, row.TotalNet, row.ForeignNet+row.TrustNet+row.DealerNet)
}

func TestMargin(t *testing.T) {
	row, err := ParseMarginRow(sheet(t, MARGIN, "/margin/balance").Data[0])
	require.NoError(t, err)
	require.Equal(t, model.MI_MARGNRow{
		Code: "3105", Name: "穩懋",
		MarginBuy: 2418, MarginSell: 1358, MarginPrevBalance: 41562, MarginBalance: 42622, MarginLimit: 105985,
		ShortBuy: 179, ShortSell: 102, ShortPrevBalance: 1125, ShortBalance: 1048, ShortLimit: 105985,
		Offset: 33,
	}, row)
	require.Equal(t, row.MarginBalance, row.MarginPrevBalance+row.MarginBuy-row.MarginSell-row.MarginRepay)
	require.Equal(t, row.ShortBalance, row.ShortPrevBalance+row.ShortSell-row.ShortBuy-row.ShortRepay)
}

func TestDayTrade(t *testing.T) {
	row, err := ParseDayTradeRow(sheet(t, DAY_TRADE, "/intraday/stat").Data[0])
	require.NoError(t, err)
	require.Equal(t, model.TWTB4URow{
		Code: "3105", Name: "穩懋", TradeShares: 28868000, BuyAmount: 16574414000, SellAmount: 16556318000,
	}, row)
}

func TestFetchRejectsHolidayAndWrongDate(t *testing.T) {
	ctx := context.Background()
	holiday := []byte(`{"stat":"ok","date":"20261206","tables":[{"fields":["代號"],"data":[]}]}`)
	_, err := serve(t, holiday, nil).Fetch(ctx, MARGIN, "20261206")
	require.ErrorIs(t, err, ErrNoData)
	_, err = serve(t, holiday, nil).Fetch(ctx, MARGIN, "20261210")
	require.ErrorContains(t, err, "requested 20261210, got 20261206")
	_, err = serve(t, []byte(`{"stat":"參數輸入錯誤"}`), nil).Fetch(ctx, MARGIN, "20261210")
	require.ErrorContains(t, err, "參數輸入錯誤")
	_, err = serve(t, nil, nil).Fetch(ctx, "NOPE", "20261210")
	require.ErrorContains(t, err, "unknown endpoint")
}

// TestInstitutionalLegacyLayout covers the 16-column sheet TPEx served
// before 2018-01-15 (row taken from the live 2018-01-12 response).
func TestInstitutionalLegacyLayout(t *testing.T) {
	row, err := ParseInstitutionalRow([]string{"3105", "穩懋", "1,996,000", "5,486,000", "-3,490,000",
		"58,000", "842,000", "-784,000", "140,000", "266,000", "363,000", "-97,000",
		"339,000", "102,000", "237,000", "-4,134,000"})
	require.NoError(t, err)
	require.Equal(t, model.T86Row{
		Code: "3105", Name: "穩懋",
		ForeignBuy: 1996000, ForeignSell: 5486000, ForeignNet: -3490000,
		TrustBuy: 58000, TrustSell: 842000, TrustNet: -784000,
		DealerBuy: 605000, DealerSell: 465000, DealerNet: 140000,
		TotalNet: -4134000,
	}, row)
	require.Equal(t, row.TotalNet, row.ForeignNet+row.TrustNet+row.DealerNet)
}

func TestInstitutionalRejectsShortRow(t *testing.T) {
	_, err := ParseInstitutionalRow(make([]string, 15))
	require.ErrorContains(t, err, "want 16 or 24")
}
