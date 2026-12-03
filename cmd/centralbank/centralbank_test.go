package centralbank

import (
	"bytes"
	"context"
	"testing"

	"github.com/bizshuk/yfin/facade"
	"github.com/stretchr/testify/require"
)

type stubStore struct {
	countries []string
	refresh   bool
}

func (s *stubStore) FetchPolicyRates(_ context.Context, countries []string, refresh bool) (*facade.PolicyRateSnapshot, error) {
	s.countries, s.refresh = countries, refresh
	return &facade.PolicyRateSnapshot{Rates: []facade.PolicyRate{
		{Country: "US", CentralBank: "FED", Rate: 3.875, AsOf: "2026-11-24",
			LastChange: &facade.PolicyRateChange{Date: "2026-09-17", Rate: 3.875, PreviousRate: 3.625, ChangeBP: 25}},
		{Country: "CH", CentralBank: "SNB", Rate: 0, AsOf: "2026-11-24"},
	}}, nil
}

func TestCentralBankCommandPrintsRatesAndChanges(t *testing.T) {
	store := &stubStore{}
	original := cachedClientProvider
	t.Cleanup(func() { cachedClientProvider = original; cfg = centralBankConfig{} })
	cachedClientProvider = func(string) (policyRateStore, error) { return store, nil }

	var out bytes.Buffer
	centralBankCmd.SetOut(&out)
	centralBankCmd.SetContext(context.Background())
	require.NoError(t, centralBankCmd.Flags().Parse([]string{"--country", "us, ch", "--refresh", "--raw-dir", t.TempDir()}))
	require.NoError(t, run(centralBankCmd, nil))

	require.Equal(t, []string{"us", "ch"}, store.countries)
	require.True(t, store.refresh)
	require.Contains(t, out.String(), "2026-09-17   +25.0")
	require.Contains(t, out.String(), "SNB   0.000")
}
