package twse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/bizshuk/yfin/model"
	"github.com/stretchr/testify/require"
)

// newFixtureClient serves file for every request and records the last path
// and encoded query.
func newFixtureClient(t *testing.T, file string, path, query *string) *Client {
	t.Helper()
	body, err := os.ReadFile(file)
	require.NoError(t, err)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*path, *query = r.URL.Path, r.URL.Query().Encode()
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return newTestClient(t, srv)
}

func TestMIIndexQuoteRowsReadsQuoteSheetAndReplacesType(t *testing.T) {
	var path, query string
	client := newFixtureClient(t, "testdata/MI_INDEX_20261210.json", &path, &query)
	raw, err := FetchMI_INDEX(context.Background(), client, "20261210", url.Values{"type": {"ALLBUT0999"}})
	require.NoError(t, err)
	require.Equal(t, "date=20261210&response=json&type=ALLBUT0999", query, "caller type replaces the default")

	rows, err := MIIndexQuoteRows(raw.(model.MI_INDEXResponse))
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, "2317", rows[0].Code)
	require.Positive(t, rows[0].Volume)
	require.Greater(t, rows[0].Amount, rows[0].Volume)

	_, err = MIIndexQuoteRows(model.MI_INDEXResponse{})
	require.ErrorIs(t, err, ErrNoData)
}
