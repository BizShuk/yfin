// Tests the yfinance-compatible Yahoo news GraphQL request and model conversion.
package yahoo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bizshuk/yfin/utils/httpx"
	"github.com/stretchr/testify/require"
)

func TestFetchNewsRequestAndDecode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/", r.URL.Path)
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))
		require.Equal(t, "finance", r.Header.Get("x-yahoo-cg-client-name"))

		var payload newsGraphQLRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, "FinanceTickerListNews", payload.OperationName)
		require.Contains(t, payload.Query, "query FinanceTickerListNews")
		require.Equal(t, newsDefaultCount, payload.Variables.MLRecsFirst)
		require.Equal(t, []string{"AAPL"}, payload.Variables.ListInput.QueryVariables.TickerSymbol)
		require.Equal(t, []string{"AAPL"}, payload.Variables.MLRecsInput.RankInput.FinanceQuoteNewsV2.TickerSymbol)

		_, _ = w.Write([]byte(`{
          "data": {"lightyearList": {"main": {"edges": [
            {"node": {"asset": {
              "__typename": "Story",
              "title": "Canonical article",
              "contentAttributes": {
                "summary": "Summary one",
                "publishTime": "2026-07-16T10:00:00Z",
                "provider": {"displayName": "Yahoo Finance"},
                "canonicalUrl": "https://finance.yahoo.com/news/one",
                "clickthroughUrl": "https://example.com/fallback-one"
              }
            }}},
            {"node": {"asset": {
              "__typename": "Video",
              "title": "Fallback video",
              "contentAttributes": {
                "summary": "Summary two",
                "publishTime": "not-a-date",
                "provider": {"displayName": "Reuters"},
                "clickthroughUrl": "https://example.com/two"
              }
            }}},
            {"node": {"asset": {
              "__typename": "Outlink",
              "title": "Outlink article",
              "description": "Outlink desc",
              "displayTime": "2026-07-16T12:00:00Z",
              "url": "https://example.com/outlink",
              "provider": {"displayName": "WSJ"}
            }}},
            {"node": {"asset": {
              "__typename": "AssetError"
            }}},
            {"node": {"asset": {
              "__typename": "Story",
              "title": "Missing URL"
            }}}
          ]}}}
        }`))
	}))
	defer server.Close()

	client := NewClient(httpx.NewClient(httpx.DefaultConfig()), "")
	client.newsBaseURL = server.URL
	items, err := client.FetchNews(context.Background(), "AAPL")
	require.NoError(t, err)
	require.Len(t, items, 3)

	require.Equal(t, "Canonical article", items[0].Title)
	require.Equal(t, "https://finance.yahoo.com/news/one", items[0].URL)
	require.Equal(t, "Yahoo Finance", items[0].Source)
	require.Equal(t, "Summary one", items[0].Summary)
	require.Equal(t, time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC), items[0].PublishedAt)
	require.Equal(t, []string{"AAPL"}, items[0].Symbols)

	require.Equal(t, "https://example.com/two", items[1].URL)
	require.Equal(t, "Reuters", items[1].Source)
	require.True(t, items[1].PublishedAt.IsZero())

	require.Equal(t, "Outlink article", items[2].Title)
	require.Equal(t, "https://example.com/outlink", items[2].URL)
	require.Equal(t, "WSJ", items[2].Source)
	require.Equal(t, "Outlink desc", items[2].Summary)
	require.Equal(t, time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC), items[2].PublishedAt)
}

func TestDecodeNewsEmptyStream(t *testing.T) {
	items, err := decodeNews([]byte(`{"data":{"lightyearList":{"main":{"edges":[]}}}}`), "AAPL")
	require.NoError(t, err)
	require.Empty(t, items)
}
