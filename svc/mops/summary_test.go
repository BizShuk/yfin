package mops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bizshuk/yfin/utils/httpx"
	"github.com/stretchr/testify/require"
)

const samplePage = `<html><body>
<table class='noBorder'><tr><th>ignored</th></tr></table>
<table class='hasBorder'><tr class='tblHead'><th>公司<br>代號</th><th>公司名稱</th><th>營業活動之淨現金流入（流出）</th></tr>
<tr class='even'><td>2801</td><td>彰銀</td><td>-40,233,600</td></tr></table>
<table class='hasBorder'><tr class='tblHead'><th>公司<br>代號</th><th>公司名稱</th><th>營業活動之淨現金流入（流出）</th></tr>
<tr class='odd'><td>2330</td><td>台積電</td><td>&nbsp;390,000,000</td></tr></table>
</body></html>`

func TestParseSummaryReadsEveryLayoutTable(t *testing.T) {
	tables, err := ParseSummary([]byte(samplePage))
	require.NoError(t, err)
	require.Len(t, tables, 2)
	require.Equal(t, []string{"公司代號", "公司名稱", "營業活動之淨現金流入（流出）"}, tables[0].Columns)
	require.Equal(t, [][]string{{"2801", "彰銀", "-40,233,600"}}, tables[0].Rows)
	require.Equal(t, "390,000,000", tables[1].Rows[0][2])
}

func TestParseSummaryRejectsTruncatedAndEmptyPages(t *testing.T) {
	_, err := ParseSummary([]byte(samplePage[:200]))
	require.ErrorIs(t, err, ErrTruncated)
	_, err = ParseSummary([]byte("<html><body>查詢無資料!</body></html>"))
	require.ErrorIs(t, err, ErrNoData)
}

func TestFetchSummarySendsROCYearAndPaddedSeason(t *testing.T) {
	var gotPath, gotYear, gotSeason, gotMarket string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotYear, gotSeason, gotMarket = r.URL.Query().Get("year"), r.URL.Query().Get("season"), r.URL.Query().Get("TYPEK")
		_, _ = w.Write([]byte(samplePage))
	}))
	defer server.Close()
	caller := httpx.NewClient(&httpx.Config{Timeout: 5 * time.Second, MaxAttempts: 1, QPS: 100, Burst: 10})
	summary, err := NewClient(caller, server.URL).FetchSummary(context.Background(), "t163sb20", "otc", 2021, 1)
	require.NoError(t, err)
	require.Equal(t, "/ajax_t163sb20", gotPath)
	require.Equal(t, "110", gotYear)
	require.Equal(t, "01", gotSeason)
	require.Equal(t, "otc", gotMarket)
	require.Equal(t, 2021, summary.Year)
	require.Len(t, summary.Tables, 2)
}

func TestValidateRequestRejectsUnknownValues(t *testing.T) {
	require.Error(t, ValidateRequest("t999", "sii", 2021, 1))
	require.Error(t, ValidateRequest("t163sb20", "tse", 2021, 1))
	require.Error(t, ValidateRequest("t163sb20", "sii", 110, 1))
	require.Error(t, ValidateRequest("t163sb20", "sii", 2021, 5))
}
