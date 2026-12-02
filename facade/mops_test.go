package facade

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/bizshuk/yfin/model"
	"github.com/stretchr/testify/require"
)

type countingMops struct{ calls int }

func (f *countingMops) FetchSummary(_ context.Context, report, market string, year, season int) (*model.MopsSummary, error) {
	f.calls++
	return &model.MopsSummary{Report: report, Market: market, Year: year, Season: season,
		Tables: []model.MopsTable{{Columns: []string{"公司代號"}, Rows: [][]string{{"2330"}}}}}, nil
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
