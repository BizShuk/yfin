// client.go — fetches policy rates from BIS and 中央銀行, then derives the
// current rate and every change (in basis points) inside the window.
package centralbank

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/bizshuk/yfin/model"
	"github.com/bizshuk/yfin/utils/httpx"
)

// Default endpoints.
const (
	BIS_BASE_URL = "https://stats.bis.org/api/v1/data/WS_CBPOL"
	CBC_RATE_URL = "https://www.cbc.gov.tw/public/data/OpenData/經研處/EG28D01.csv"
)

// Client fetches central bank policy rates through an httpx transport.
type Client struct {
	caller  httpx.Caller
	bisURL  string
	cbcURL  string
	nowFunc func() time.Time
}

// NewClient returns a Client; empty URLs select the official endpoints.
func NewClient(caller httpx.Caller, bisURL, cbcURL string) *Client {
	if bisURL == "" {
		bisURL = BIS_BASE_URL
	}
	if cbcURL == "" {
		cbcURL = CBC_RATE_URL
	}
	return &Client{caller: caller, bisURL: strings.TrimRight(bisURL, "/"), cbcURL: cbcURL, nowFunc: time.Now}
}

// FetchPolicyRates returns the current rate and changes since `since` for
// every requested country (empty = all). A failing source or a country
// without data is reported in the joined error while the other rates are
// still returned.
func (c *Client) FetchPolicyRates(ctx context.Context, countries []string, since time.Time) (*model.PolicyRateSnapshot, error) {
	banks, err := Lookup(countries)
	if err != nil {
		return nil, err
	}
	now := c.nowFunc()
	sinceDay := since.Format(time.DateOnly)
	snapshot := &model.PolicyRateSnapshot{FetchedAt: now.UTC(), Since: sinceDay, Rates: []model.PolicyRate{}}

	var errs []error
	var bisAreas []string
	for _, bank := range banks {
		if bank.Source == SOURCE_BIS {
			bisAreas = append(bisAreas, bank.Country)
		}
	}
	var bisSeries map[string][]Observation
	if len(bisAreas) > 0 {
		if bisSeries, err = c.fetchBIS(ctx, bisAreas, sinceDay); err != nil {
			errs = append(errs, err)
		}
	}

	for _, bank := range banks {
		var observations []Observation
		asOf := ""
		switch bank.Source {
		case SOURCE_BIS:
			if bisSeries == nil {
				continue
			}
			observations = bisSeries[bank.Country]
			if len(observations) > 0 {
				asOf = observations[len(observations)-1].Date
			}
		case SOURCE_CBC:
			if observations, err = c.fetchCBC(ctx); err != nil {
				errs = append(errs, err)
				continue
			}
			// The CBC table lists each rate from its effective date onward.
			asOf = now.Format(time.DateOnly)
		}
		if len(observations) == 0 {
			errs = append(errs, fmt.Errorf("centralbank: %s (%s) has no %s observations since %s",
				bank.Country, bank.Abbr, bank.Source, sinceDay))
			continue
		}
		snapshot.Rates = append(snapshot.Rates, BuildPolicyRate(bank, observations, sinceDay, asOf))
	}
	return snapshot, errors.Join(errs...)
}

// MIN_CHANGE_BP is the smallest move recorded as a rate change; smaller
// differences are data noise (e.g. BIS AU 4.5001 against 4.50).
const MIN_CHANGE_BP = 1.0

// BuildPolicyRate derives the current rate and the changes dated on or after
// sinceDay from date-ordered observations. Each observation is compared with
// the last accepted rate, so sub-basis-point noise neither creates a change
// nor shifts the baseline.
func BuildPolicyRate(bank Bank, observations []Observation, sinceDay, asOf string) model.PolicyRate {
	rate := model.PolicyRate{
		Country:     bank.Country,
		CentralBank: bank.Abbr,
		Source:      bank.Source,
		AsOf:        asOf,
		Changes:     []model.PolicyRateChange{},
	}
	accepted := observations[0].Rate
	for _, current := range observations[1:] {
		changeBP := math.Round((current.Rate-accepted)*1000) / 10
		if math.Abs(changeBP) < MIN_CHANGE_BP {
			continue
		}
		if current.Date >= sinceDay {
			rate.Changes = append(rate.Changes, model.PolicyRateChange{
				Date:         current.Date,
				Rate:         current.Rate,
				PreviousRate: accepted,
				ChangeBP:     changeBP,
			})
		}
		accepted = current.Rate
	}
	rate.Rate = accepted
	if n := len(rate.Changes); n > 0 {
		last := rate.Changes[n-1]
		rate.LastChange = &last
	}
	return rate
}

func (c *Client) fetchBIS(ctx context.Context, areas []string, sinceDay string) (map[string][]Observation, error) {
	target := c.bisURL + "/D." + strings.Join(areas, "+") + "/all"
	query := url.Values{"startPeriod": {sinceDay}, "detail": {"dataonly"}, "format": {"csv"}}
	body, _, err := c.caller.Get(ctx, target, query)
	if err != nil {
		return nil, fmt.Errorf("centralbank: fetch BIS policy rates: %w", err)
	}
	return ParseBIS(body)
}

func (c *Client) fetchCBC(ctx context.Context) ([]Observation, error) {
	body, _, err := c.caller.Get(ctx, c.cbcURL, nil)
	if err != nil {
		return nil, fmt.Errorf("centralbank: fetch CBC rates: %w", err)
	}
	return ParseCBC(body)
}
