// twtb4u_test.go — `FetchTWTB4U` against a trimmed live response, empty-sheet and no-data mapping.
package twse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/bizshuk/yfin/model"
	"github.com/stretchr/testify/require"
)

func TestFetchTWTB4U_Decode(t *testing.T) {
	var path, query string
	client := newFixtureClient(t, "testdata/TWTB4U_20261210.json", &path, &query)
	raw, err := FetchTWTB4U(context.Background(), client, "20261210", nil)
	require.NoError(t, err)
	require.Equal(t, "/dayTrading/TWTB4U", path)
	require.Equal(t, "date=20261210&response=json&selectType=All", query)

	resp := raw.(model.TWTB4UResponse)
	require.Len(t, resp.Data, 2)
	require.Len(t, resp.Tables, 1, "market-total sheet stays available")
	row, err := ParseTWTB4URow(resp.Data[1])
	require.NoError(t, err)
	require.Equal(t, model.TWTB4URow{
		Code: "2330", Name: "台積電", SuspendNote: "Y",
		TradeShares: 3957000, BuyAmount: 8419825000, SellAmount: 8394445000,
	}, row)
}

func TestFetchTWTB4U_EmptySheetIsNoData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"stat":"OK","date":"20261206","tables":[{"fields":["當日沖銷交易成交股數"],"data":[]},{}]}`))
	}))
	defer srv.Close()
	_, err := FetchTWTB4U(context.Background(), newTestClient(t, srv), "20261206", nil)
	require.ErrorIs(t, err, ErrNoData)
}

func TestFetchTWTB4U_EligibleListWithoutStatisticsIsNoData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"stat":"OK","date":"20261023","tables":[{"title":"115年10月23日 當日沖銷交易標的","fields":["證券代號","證券名稱","暫停現股賣出後\\n現款買進當沖註記"],"data":[["2330","台積電","Y"]]},{}]}`))
	}))
	defer srv.Close()
	_, err := FetchTWTB4U(context.Background(), newTestClient(t, srv), "20261023", nil)
	require.ErrorIs(t, err, ErrNoData)
}

func TestFetchTWTB4U_NoData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"很抱歉，沒有符合條件的資料!","fields":[],"data":[]}`))
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	_, err := FetchTWTB4U(context.Background(), client, "20260620", url.Values{})
	if err == nil {
		t.Fatal("expected error for no-data response, got nil")
	}
	if !strings.Contains(err.Error(), "no data") {
		t.Fatalf("expected ErrNoData, got: %v", err)
	}
}

func TestFetchTWTB4U_EmptyDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	client := newTestClient(t, srv)
	_, err := FetchTWTB4U(context.Background(), client, "", url.Values{})
	if err == nil {
		t.Fatal("expected error for empty date, got nil")
	}
}
