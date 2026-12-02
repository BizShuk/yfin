package facade

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/bizshuk/yfin/model"
	"github.com/stretchr/testify/require"
)

type countingMops struct {
	calls    int
	cfCalls  int
	cfNoData bool
}

func (f *countingMops) FetchSummary(_ context.Context, report, market string, year, season int) (*model.MopsSummary, error) {
	f.calls++
	return &model.MopsSummary{Report: report, Market: market, Year: year, Season: season,
		Tables: []model.MopsTable{{Columns: []string{"公司代號"}, Rows: [][]string{{"2330"}}}}}, nil
}

func (f *countingMops) FetchCashFlow(_ context.Context, companyID string, year, season int) (*model.MopsCashFlow, error) {
	f.cfCalls++
	if f.cfNoData {
		return nil, MopsErrNoData
	}
	return &model.MopsCashFlow{
		CompanyID:  companyID,
		Year:       year,
		Season:     season,
		ReportType: "合併",
		Titles:     []model.MopsTitle{{Main: "會計項目"}},
		ReportList: [][]string{{"　取得不動產、廠房及設備", "-248,028,725", "-192,559,626"}},
	}, nil
}

func TestCachedMopsClientPersistsRawPageAndReusesIt(t *testing.T) {
	root := t.TempDir()
	upstream := &countingMops{}
	client, err := newCachedMopsClient(root, upstream)
	require.NoError(t, err)

	first, err := client.FetchSummary(context.Background(), "t163sb20", "sii", 2021, 1, false)
	require.NoError(t, err)
	require.FileExists(t, filepath.Join(root, "mops", "t163sb20", "sii_2021Q1.json"))
	second, err := client.FetchSummary(context.Background(), "t163sb20", "sii", 2021, 1, false)
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Equal(t, 1, upstream.calls)

	_, err = client.FetchSummary(context.Background(), "t163sb20", "sii", 2021, 1, true)
	require.NoError(t, err)
	require.Equal(t, 2, upstream.calls)
}

func TestCachedMopsClientPersistsCashFlowReusesAndSkipsNoData(t *testing.T) {
	root := t.TempDir()
	upstream := &countingMops{}
	client, err := newCachedMopsClient(root, upstream)
	require.NoError(t, err)

	first, err := client.FetchCashFlow(context.Background(), "2330", 2021, 1, false)
	require.NoError(t, err)
	cacheFile := filepath.Join(root, "mops", "t164sb05", "2330_2021Q1.json")
	require.FileExists(t, cacheFile)

	second, err := client.FetchCashFlow(context.Background(), "2330", 2021, 1, false)
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Equal(t, 1, upstream.cfCalls)

	_, err = client.FetchCashFlow(context.Background(), "2330", 2021, 1, true)
	require.NoError(t, err)
	require.Equal(t, 2, upstream.cfCalls)

	upstream.cfNoData = true
	_, err = client.FetchCashFlow(context.Background(), "2801", 2021, 1, false)
	require.True(t, errors.Is(err, MopsErrNoData))
	require.NoFileExists(t, filepath.Join(root, "mops", "t164sb05", "2801_2021Q1.json"))

	_, err = client.FetchCashFlow(context.Background(), "../2330", 2021, 1, false)
	require.Error(t, err)
}

func TestNewMopsClientSeparatesSummaryAndStatementClients(t *testing.T) {
	client := NewMopsClient()
	require.NotNil(t, client.inner)
	require.NotNil(t, client.statement)
	require.NotSame(t, client.inner, client.statement)
}
