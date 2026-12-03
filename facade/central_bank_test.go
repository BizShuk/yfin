package facade

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/stretchr/testify/require"
)

type stubPolicyRateFetcher struct {
	snapshot *model.PolicyRateSnapshot
	err      error
	calls    int
}

func (s *stubPolicyRateFetcher) FetchPolicyRates(_ context.Context, countries []string, since time.Time) (*model.PolicyRateSnapshot, error) {
	s.calls++
	if countries != nil || !since.Equal(PolicyRateHistoryStart) {
		return nil, errors.New("cached client must fetch every bank from the fixed history start")
	}
	return s.snapshot, s.err
}

func testPolicyRateSnapshot() *model.PolicyRateSnapshot {
	return &model.PolicyRateSnapshot{
		Since: "2000-01-01",
		Rates: []model.PolicyRate{
			{Country: "JP", CentralBank: "BOJ", Rate: 1.25},
			{Country: "US", CentralBank: "FED", Rate: 3.875},
		},
	}
}

func TestCachedCentralBankClientReadsTodaysSnapshot(t *testing.T) {
	root := t.TempDir()
	upstream := &stubPolicyRateFetcher{snapshot: testPolicyRateSnapshot()}
	now := func() time.Time { return time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC) }
	client, err := newCachedCentralBankClient(root, upstream, now)
	require.NoError(t, err)

	first, err := client.FetchPolicyRates(context.Background(), []string{"us"}, false)
	require.NoError(t, err)
	require.Len(t, first.Rates, 1)
	require.Equal(t, "FED", first.Rates[0].CentralBank)
	_, err = os.Stat(filepath.Join(root, "central-bank", "policy-rates", "2026-12-03.json"))
	require.NoError(t, err)

	second, err := client.FetchPolicyRates(context.Background(), nil, false)
	require.NoError(t, err)
	require.Len(t, second.Rates, 2)
	require.Equal(t, 1, upstream.calls, "same-day reads come from the cache")

	_, err = client.FetchPolicyRates(context.Background(), nil, true)
	require.NoError(t, err)
	require.Equal(t, 2, upstream.calls, "refresh re-downloads")
}

func TestCachedCentralBankClientSkipsCacheOnPartialFetch(t *testing.T) {
	root := t.TempDir()
	upstream := &stubPolicyRateFetcher{snapshot: testPolicyRateSnapshot(), err: errors.New("cbc down")}
	client, err := newCachedCentralBankClient(root, upstream, time.Now)
	require.NoError(t, err)

	snapshot, err := client.FetchPolicyRates(context.Background(), nil, false)
	require.ErrorContains(t, err, "cbc down")
	require.Len(t, snapshot.Rates, 2)
	_, statErr := os.Stat(filepath.Join(root, PolicyRateCachePath(time.Now().Format(time.DateOnly))))
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestCachedCentralBankClientRejectsUnknownCountry(t *testing.T) {
	client, err := newCachedCentralBankClient(t.TempDir(), &stubPolicyRateFetcher{}, time.Now)
	require.NoError(t, err)
	_, err = client.FetchPolicyRates(context.Background(), []string{"SG"}, false)
	require.ErrorContains(t, err, "unsupported country")
}
