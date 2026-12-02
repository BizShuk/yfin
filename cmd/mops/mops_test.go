package mops

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bizshuk/yfin/facade"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/require"
)

type stubMopsStore struct {
	summaries      map[string]*facade.MopsSummary
	summaryCalls   []string
	cashFlowCalls  []string
	cashFlowErrors map[string]error
}

func (s *stubMopsStore) FetchSummary(_ context.Context, report, market string, year, season int, refresh bool) (*facade.MopsSummary, error) {
	key := report + ":" + market + ":" + (quarter{year, season}).String()
	s.summaryCalls = append(s.summaryCalls, key)
	if sum, ok := s.summaries[key]; ok {
		return sum, nil
	}
	return nil, facade.MopsErrNoData
}

func (s *stubMopsStore) FetchCashFlow(_ context.Context, companyID string, year, season int, refresh bool) (*facade.MopsCashFlow, error) {
	key := companyID + ":" + (quarter{year, season}).String()
	s.cashFlowCalls = append(s.cashFlowCalls, key)
	if err, ok := s.cashFlowErrors[companyID]; ok {
		return nil, err
	}
	return &facade.MopsCashFlow{
		CompanyID:  companyID,
		Year:       year,
		Season:     season,
		ReportList: [][]string{{"　取得不動產、廠房及設備", "-100", "-50"}},
	}, nil
}

func resetMopsFlags(t *testing.T) {
	t.Helper()
	origCfg := mopsCfg
	origProvider := cachedClientProvider
	origNow := nowProvider
	t.Cleanup(func() {
		mopsCfg = origCfg
		cachedClientProvider = origProvider
		nowProvider = origNow
		mopsCmd.Flags().VisitAll(func(f *pflag.Flag) {
			_ = f.Value.Set(f.DefValue)
			f.Changed = false
		})
	})
	mopsCmd.Flags().VisitAll(func(f *pflag.Flag) {
		_ = f.Value.Set(f.DefValue)
		f.Changed = false
	})
	mopsCfg = mopsConfig{
		reports: "t163sb04,t163sb05,t163sb20",
		markets: "sii,otc",
		timeout: 24 * time.Hour,
	}
}

func TestQuarterRangeCrossesYears(t *testing.T) {
	from, err := parseQuarter("2025q3")
	require.NoError(t, err)
	to, err := parseQuarter("2026Q2")
	require.NoError(t, err)
	require.Equal(t, []quarter{{2025, 3}, {2025, 4}, {2026, 1}, {2026, 2}}, quarterRange(from, to))
	_, err = parseQuarter("2026Q5")
	require.Error(t, err)
}

func TestResolveQuarterRangeSupportsFromStartAndDays(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

	from, to, err := resolveQuarterRange(mopsConfig{from: "2021Q1", to: "2021Q2"}, now)
	require.NoError(t, err)
	require.Equal(t, quarter{2021, 1}, from)
	require.Equal(t, quarter{2021, 2}, to)

	from, to, err = resolveQuarterRange(mopsConfig{start: "2024-02-15", end: "2024-11-20"}, now)
	require.NoError(t, err)
	require.Equal(t, quarter{2024, 1}, from)
	require.Equal(t, quarter{2024, 4}, to)

	from, to, err = resolveQuarterRange(mopsConfig{start: "2026-07-05"}, now)
	require.NoError(t, err)
	require.Equal(t, quarter{2026, 3}, from)
	require.Equal(t, quarter{2026, 4}, to)

	from, to, err = resolveQuarterRange(mopsConfig{days: 90}, now)
	require.NoError(t, err)
	require.Equal(t, quarter{2026, 3}, from)
	require.Equal(t, quarter{2026, 4}, to)

	_, _, err = resolveQuarterRange(mopsConfig{}, now)
	require.Error(t, err)
	_, _, err = resolveQuarterRange(mopsConfig{from: "2021Q1", days: 30}, now)
	require.Error(t, err)
	_, _, err = resolveQuarterRange(mopsConfig{start: "2024-05-01", end: "2024-01-01"}, now)
	require.Error(t, err)
	_, _, err = resolveQuarterRange(mopsConfig{days: -5}, now)
	require.Error(t, err)
}

func TestResolveCompanyOverrideAndTickerNormalization(t *testing.T) {
	ids, ok, err := resolveCompanyOverride("2330, 2801,2330", "")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []string{"2330", "2801"}, ids)

	ids, ok, err = resolveCompanyOverride("", "2330.TW, 3081.TWO, 2801")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, []string{"2330", "3081", "2801"}, ids)

	_, _, err = resolveCompanyOverride("2330", "2330.TW")
	require.Error(t, err)
}

func TestRunMopsCashFlowDerivesCompaniesFromSummaryAndContinuesOnError(t *testing.T) {
	resetMopsFlags(t)
	stub := &stubMopsStore{
		summaries: map[string]*facade.MopsSummary{
			"t163sb20:sii:2021Q1": {
				Report: "t163sb20",
				Market: "sii",
				Year:   2021,
				Season: 1,
				Tables: []facade.MopsTable{
					{Columns: []string{"公司代號"}, Rows: [][]string{{"2801"}, {"2330"}}},
					{Columns: []string{"公司代號"}, Rows: [][]string{{"2330"}, {"1101"}}},
				},
			},
			"t163sb20:otc:2021Q1": {
				Report: "t163sb20",
				Market: "otc",
				Year:   2021,
				Season: 1,
				Tables: []facade.MopsTable{
					{Columns: []string{"公司代號"}, Rows: [][]string{{"3081"}}},
				},
			},
		},
		cashFlowErrors: map[string]error{
			"1101": errors.New("boom 1101"),
			"3081": facade.MopsErrNoData,
		},
	}
	cachedClientProvider = func(string) (mopsStoreClient, error) { return stub, nil }

	var stdout, stderr bytes.Buffer
	testCmd := &cobra.Command{}
	testCmd.Flags().AddFlagSet(mopsCmd.Flags())
	require.NoError(t, testCmd.Flags().Set("report", "t164sb05"))
	require.NoError(t, testCmd.Flags().Set("from", "2021Q1"))
	require.NoError(t, testCmd.Flags().Set("raw-dir", t.TempDir()))
	testCmd.SetOut(&stdout)
	testCmd.SetErr(&stderr)

	err := runMops(testCmd, nil)
	require.Error(t, err)
	require.Contains(t, err.Error(), "boom 1101")
	require.Equal(t, []string{"t163sb20:sii:2021Q1", "t163sb20:otc:2021Q1"}, stub.summaryCalls)
	require.Equal(t, []string{"2801:2021Q1", "2330:2021Q1", "1101:2021Q1", "3081:2021Q1"}, stub.cashFlowCalls)
	require.Contains(t, stdout.String(), "mops: ok=2 no_data=1 failed=1")
	require.Contains(t, stderr.String(), "ERROR: boom 1101")
}

func TestRunMopsTickerAndDaysDefaultsToCashFlow(t *testing.T) {
	resetMopsFlags(t)
	stub := &stubMopsStore{}
	cachedClientProvider = func(string) (mopsStoreClient, error) { return stub, nil }
	nowProvider = func() time.Time { return time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC) }

	var stdout bytes.Buffer
	testCmd := &cobra.Command{}
	testCmd.Flags().AddFlagSet(mopsCmd.Flags())
	require.NoError(t, testCmd.Flags().Set("ticker", "2330.TW"))
	require.NoError(t, testCmd.Flags().Set("days", "90"))
	require.NoError(t, testCmd.Flags().Set("raw-dir", t.TempDir()))
	testCmd.SetOut(&stdout)

	err := runMops(testCmd, nil)
	require.NoError(t, err)
	require.Empty(t, stub.summaryCalls)
	require.Equal(t, []string{"2330:2026Q3", "2330:2026Q4"}, stub.cashFlowCalls)
	require.Contains(t, stdout.String(), "mops: ok=2 no_data=0 failed=0")
}
