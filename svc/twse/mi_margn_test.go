// mi_margn_test.go — `FetchMI_MARGN` against a trimmed live response, empty-sheet and no-data mapping.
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

func TestFetchMI_MARGN_Decode(t *testing.T) {
	var path, query string
	client := newFixtureClient(t, "testdata/MI_MARGN_20261210.json", &path, &query)
	raw, err := FetchMI_MARGN(context.Background(), client, "20261210", nil)
	require.NoError(t, err)
	require.Equal(t, "/marginTrading/MI_MARGN", path)
	require.Equal(t, "date=20261210&response=json&selectType=ALL", query)

	resp := raw.(model.MI_MARGNResponse)
	require.Len(t, resp.Data, 2)
	require.Len(t, resp.Tables, 1, "market-total sheet stays available")
	row, err := ParseMI_MARGNRow(resp.Data[0])
	require.NoError(t, err)
	require.Equal(t, model.MI_MARGNRow{
		Code: "2317", Name: "鴻海",
		MarginBuy: 1072, MarginSell: 189, MarginRepay: 1,
		MarginPrevBalance: 45775, MarginBalance: 46657, MarginLimit: 3518936,
		ShortBuy: 12, ShortSell: 5, ShortRepay: 0,
		ShortPrevBalance: 612, ShortBalance: 605, ShortLimit: 3518936,
	}, row)
	require.Equal(t, row.MarginBalance, row.MarginPrevBalance+row.MarginBuy-row.MarginSell-row.MarginRepay)
	require.Equal(t, row.ShortBalance, row.ShortPrevBalance+row.ShortSell-row.ShortBuy-row.ShortRepay)
}

func TestFetchMI_MARGN_EmptySheetIsNoData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"stat":"OK","date":"20261206","tables":[{"fields":["代號"],"data":[]},{}]}`))
	}))
	defer srv.Close()
	_, err := FetchMI_MARGN(context.Background(), newTestClient(t, srv), "20261206", nil)
	require.ErrorIs(t, err, ErrNoData)
}

func TestFetchMI_MARGN_NoData(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"stat":"很抱歉，沒有符合條件的資料!","fields":[],"data":[]}`))
	}))
	defer srv.Close()

	client := newTestClient(t, srv)
	_, err := FetchMI_MARGN(context.Background(), client, "20260620", url.Values{})
	if err == nil {
		t.Fatal("expected error for no-data response, got nil")
	}
	if !strings.Contains(err.Error(), "no data") {
		t.Fatalf("expected ErrNoData, got: %v", err)
	}
}
