// central_bank.go — central bank policy rate DTOs shared by svc/centralbank,
// facade and downstream consumers.
package model

import "time"

// PolicyRateChange is one effective change of a central bank policy rate.
// Rates are in percent; ChangeBP = (Rate - PreviousRate) * 100.
type PolicyRateChange struct {
	Date         string  `json:"date"` // YYYY-MM-DD effective date
	Rate         float64 `json:"rate"`
	PreviousRate float64 `json:"previous_rate"`
	ChangeBP     float64 `json:"change_bp"`
}

// PolicyRate is one central bank's current policy rate and the changes
// observed since the snapshot's Since date.
type PolicyRate struct {
	Country     string `json:"country"`      // ISO 3166 alpha-2; XM = euro area
	CentralBank string `json:"central_bank"` // abbreviation, e.g. FED, ECB, CBC
	Source      string `json:"source"`       // bis | cbc
	// AsOf is the latest date the rate is known to be in effect: the last
	// BIS daily observation, or the fetch date for the CBC change table.
	AsOf string  `json:"as_of"`
	Rate float64 `json:"rate"`
	// LastChange is the most recent change inside the window; nil when the
	// rate did not move since Since.
	LastChange *PolicyRateChange  `json:"last_change"`
	Changes    []PolicyRateChange `json:"changes"` // oldest first
}

// PolicyRateSnapshot is one fetch of every requested central bank.
type PolicyRateSnapshot struct {
	FetchedAt time.Time    `json:"fetched_at"`
	Since     string       `json:"since"` // YYYY-MM-DD window start
	Rates     []PolicyRate `json:"rates"` // sorted by country
}
