package centralbank

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/utils/httpx"
	"github.com/stretchr/testify/require"
)

const bisCSV = `FREQ,REF_AREA,TIME_PERIOD,OBS_VALUE
D,US,2025-12-10,3.875
D,US,2025-12-11,3.625
D,US,2026-09-16,3.625
D,US,2026-09-17,3.875
D,US,2026-11-24,3.875
D,PH,2026-11-21,4.5
D,PH,2026-11-22,NaN
`

const cbcCSV = "\xef\xbb\xbf\"日\",\"重貼現(%)\",\"擔保放款融通(%)\",\"短期融通(%)\"\n" +
	"\"20230324\",\"1.875\",\"2.250\",\"4.125\"\n" +
	"\"20240322\",\"2.000\",\"2.375\",\"4.250\"\n"

type stubCaller struct {
	bodies map[string]string
	calls  []string
}

func (s *stubCaller) Get(_ context.Context, target string, query url.Values) ([]byte, *httpx.Meta, error) {
	s.calls = append(s.calls, target+"?"+query.Encode())
	for prefix, body := range s.bodies {
		if strings.HasPrefix(target, prefix) {
			return []byte(body), &httpx.Meta{}, nil
		}
	}
	return nil, nil, errors.New("httpx: status 404: not found")
}

func TestParseBISDropsNaNAndGroupsByArea(t *testing.T) {
	series, err := ParseBIS([]byte(bisCSV))
	require.NoError(t, err)
	require.Len(t, series["US"], 5)
	require.Equal(t, []Observation{{Date: "2026-11-21", Rate: 4.5}}, series["PH"])
}

func TestParseCBCStripsBOMAndNormalizesDates(t *testing.T) {
	observations, err := ParseCBC([]byte(cbcCSV))
	require.NoError(t, err)
	require.Equal(t, []Observation{{"2023-03-24", 1.875}, {"2024-03-22", 2.0}}, observations)
}

func TestBuildPolicyRateComputesChangesInsideWindow(t *testing.T) {
	series, err := ParseBIS([]byte(bisCSV))
	require.NoError(t, err)
	rate := BuildPolicyRate(Bank{"US", "FED", SOURCE_BIS}, series["US"], "2026-01-01", "2026-11-24")
	require.Equal(t, 3.875, rate.Rate)
	require.Len(t, rate.Changes, 1, "the 2025-12-11 cut is before the window")
	require.NotNil(t, rate.LastChange)
	require.Equal(t, "2026-09-17", rate.LastChange.Date)
	require.Equal(t, 3.625, rate.LastChange.PreviousRate)
	require.Equal(t, 25.0, rate.LastChange.ChangeBP)
}

func TestFetchPolicyRatesReturnsPartialResultWithJoinedError(t *testing.T) {
	caller := &stubCaller{bodies: map[string]string{"https://bis.test": bisCSV}}
	client := NewClient(caller, "https://bis.test", "https://cbc.test/rates.csv")
	client.nowFunc = func() time.Time { return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) }

	snapshot, err := client.FetchPolicyRates(context.Background(), []string{"us", "tw", "ph"}, time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC))
	require.Error(t, err)
	require.Contains(t, err.Error(), "fetch CBC rates")
	require.Len(t, snapshot.Rates, 2)
	require.Equal(t, "PH", snapshot.Rates[0].Country)
	require.Nil(t, snapshot.Rates[0].LastChange)
	require.Equal(t, "US", snapshot.Rates[1].Country)
	require.Len(t, snapshot.Rates[1].Changes, 2)
	require.Equal(t, -25.0, snapshot.Rates[1].Changes[0].ChangeBP)
	require.Contains(t, caller.calls[0], "/D.PH+US/all?detail=dataonly&format=csv&startPeriod=2025-01-01")
}

func TestFetchPolicyRatesUsesFetchDateAsCBCAsOf(t *testing.T) {
	caller := &stubCaller{bodies: map[string]string{"https://cbc.test": cbcCSV}}
	client := NewClient(caller, "https://bis.test", "https://cbc.test/rates.csv")
	client.nowFunc = func() time.Time { return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) }

	snapshot, err := client.FetchPolicyRates(context.Background(), []string{"TW"}, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Len(t, snapshot.Rates, 1)
	tw := snapshot.Rates[0]
	require.Equal(t, "CBC", tw.CentralBank)
	require.Equal(t, "2026-12-03", tw.AsOf)
	require.Equal(t, 2.0, tw.Rate)
	require.Equal(t, 12.5, tw.LastChange.ChangeBP)
	require.Len(t, caller.calls, 1, "BIS is not called for CBC-only requests")
}

func TestBuildPolicyRateIgnoresSubBasisPointNoise(t *testing.T) {
	observations := []Observation{
		{"2010-09-01", 4.5}, {"2010-09-03", 4.5001}, {"2010-09-06", 4.5},
		{"2010-11-03", 4.75}, {"2010-11-23", 4.7538}, {"2010-11-24", 4.75},
	}
	rate := BuildPolicyRate(Bank{"AU", "RBA", SOURCE_BIS}, observations, "2010-01-01", "2010-11-24")
	require.Equal(t, 4.75, rate.Rate)
	require.Len(t, rate.Changes, 1)
	require.Equal(t, policyChange("2010-11-03", 4.75, 4.5, 25), rate.Changes[0])
}

func policyChange(date string, rate, previous, bp float64) model.PolicyRateChange {
	return model.PolicyRateChange{Date: date, Rate: rate, PreviousRate: previous, ChangeBP: bp}
}

func TestLookupRejectsUnsupportedCountry(t *testing.T) {
	_, err := Lookup([]string{"SG"})
	require.ErrorContains(t, err, "unsupported country")
}
