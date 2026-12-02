package mops

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bizshuk/yfin/utils/httpx"
	"github.com/stretchr/testify/require"
)

const sampleCashFlowJSON = `{
  "code": 200,
  "message": "查詢成功",
  "result": {
    "reportType": "合併",
    "year": "110",
    "season": "1",
    "titles": [
      {"main": "會計項目", "sub": []},
      {"main": "110年01月01日至110年03月31日", "sub": [{"main": "金額", "sub": []}]},
      {"main": "109年01月01日至109年03月31日", "sub": [{"main": "金額", "sub": []}]}
    ],
    "reportList": [
      ["營業活動之現金流量－間接法", "", ""],
      ["　取得不動產、廠房及設備", "-248,028,725", "-192,559,626"]
    ]
  }
}`

func TestFetchCashFlowSendsROCYearUnpaddedSeasonAndDecodesGzip(t *testing.T) {
	var gotPath, gotContentType, gotAcceptEncoding string
	var gotReq cashFlowRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		gotAcceptEncoding = r.Header.Get("Accept-Encoding")
		rawBody, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(rawBody, &gotReq))

		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Type", "application/json")
		gz := gzip.NewWriter(w)
		_, _ = gz.Write([]byte(sampleCashFlowJSON))
		_ = gz.Close()
	}))
	defer server.Close()

	hc := httpx.NewClient(&httpx.Config{Timeout: 5 * time.Second, MaxAttempts: 1, QPS: 100, Burst: 10})
	cf, err := NewStatementClient(hc, server.URL).FetchCashFlow(context.Background(), "2330", 2021, 1)
	require.NoError(t, err)
	require.Equal(t, "/t164sb05", gotPath)
	require.Equal(t, "application/json", gotContentType)
	require.Equal(t, "gzip", gotAcceptEncoding)
	require.Equal(t, cashFlowRequest{
		CompanyID:           "2330",
		DataType:            "2",
		Season:              "1",
		Year:                "110",
		SubsidiaryCompanyID: "",
	}, gotReq)

	require.Equal(t, "2330", cf.CompanyID)
	require.Equal(t, 2021, cf.Year)
	require.Equal(t, 1, cf.Season)
	require.Equal(t, "合併", cf.ReportType)
	require.Len(t, cf.Titles, 3)
	require.Equal(t, "110年01月01日至110年03月31日", cf.Titles[1].Main)
	require.Equal(t, [][]string{
		{"營業活動之現金流量－間接法", "", ""},
		{"　取得不動產、廠房及設備", "-248,028,725", "-192,559,626"},
	}, cf.ReportList)
}

func TestFetchCashFlowReplaysBodyOnRetry(t *testing.T) {
	var attempts atomic.Int32
	var payloads []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		payloads = append(payloads, string(raw))
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(sampleCashFlowJSON))
	}))
	defer server.Close()

	hc := httpx.NewClient(&httpx.Config{
		Timeout:       5 * time.Second,
		MaxAttempts:   2,
		BackoffBaseMs: 1,
		MaxDelayMs:    10,
		QPS:           100,
		Burst:         10,
	})
	cf, err := NewStatementClient(hc, server.URL).FetchCashFlow(context.Background(), "2330", 2021, 1)
	require.NoError(t, err)
	require.Equal(t, int32(2), attempts.Load())
	require.Len(t, payloads, 2)
	require.Equal(t, payloads[0], payloads[1])
	require.Equal(t, "合併", cf.ReportType)
}

func TestParseCashFlowHandlesNoDataAndErrors(t *testing.T) {
	_, err := ParseCashFlow("2330", 2026, 4, []byte(`{"code":406,"message":"查無相符資料","result":null}`))
	require.ErrorIs(t, err, ErrNoData)

	_, err = ParseCashFlow("2330", 2026, 4, []byte(`{"code":200,"message":"查詢成功","result":{"reportType":"合併","titles":[],"reportList":[]}}`))
	require.ErrorIs(t, err, ErrNoData)

	_, err = ParseCashFlow("9999", 2021, 1, []byte(`{"code":500,"message":"公司代號格式錯誤","result":null}`))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoData)
	require.Contains(t, err.Error(), "公司代號格式錯誤")

	_, err = ParseCashFlow("2330", 2021, 1, []byte(`<html>security block</html>`))
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoData)
}

func TestValidateStatementRequest(t *testing.T) {
	require.NoError(t, ValidateStatementRequest("2330", 2021, 1))
	require.Error(t, ValidateStatementRequest("", 2021, 1))
	require.Error(t, ValidateStatementRequest("2330", 110, 1))
	require.Error(t, ValidateStatementRequest("2330", 2021, 5))
}
