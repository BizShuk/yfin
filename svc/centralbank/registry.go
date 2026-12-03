// registry.go — supported central banks and the source each policy rate is
// read from. Singapore's MAS steers the S$NEER instead of a policy rate, so
// it has no entry.
package centralbank

import (
	"fmt"
	"slices"
	"strings"
)

// Source identifiers recorded on every PolicyRate.
const (
	SOURCE_BIS = "bis" // BIS WS_CBPOL daily central bank policy rates
	SOURCE_CBC = "cbc" // 中央銀行 重貼現率 open data (Taiwan)
)

// Bank is one supported central bank.
type Bank struct {
	Country string // ISO 3166 alpha-2; XM = euro area (BIS REF_AREA)
	Abbr    string
	Source  string
}

// Banks lists every supported central bank, sorted by country.
var Banks = []Bank{
	{"AU", "RBA", SOURCE_BIS},
	{"BR", "BCB", SOURCE_BIS},
	{"CA", "BOC", SOURCE_BIS},
	{"CH", "SNB", SOURCE_BIS},
	{"CN", "PBOC", SOURCE_BIS},
	{"GB", "BOE", SOURCE_BIS},
	{"HK", "HKMA", SOURCE_BIS},
	{"ID", "BI", SOURCE_BIS},
	{"IN", "RBI", SOURCE_BIS},
	{"JP", "BOJ", SOURCE_BIS},
	{"KR", "BOK", SOURCE_BIS},
	{"MX", "Banxico", SOURCE_BIS},
	{"NO", "NB", SOURCE_BIS},
	{"NZ", "RBNZ", SOURCE_BIS},
	{"PH", "BSP", SOURCE_BIS},
	{"PL", "NBP", SOURCE_BIS},
	{"RU", "CBR", SOURCE_BIS},
	{"SE", "Riksbank", SOURCE_BIS},
	{"TH", "BOT", SOURCE_BIS},
	{"TR", "CBRT", SOURCE_BIS},
	{"TW", "CBC", SOURCE_CBC},
	{"US", "FED", SOURCE_BIS},
	{"XM", "ECB", SOURCE_BIS},
	{"ZA", "SARB", SOURCE_BIS},
}

// Countries returns every supported country code.
func Countries() []string {
	out := make([]string, 0, len(Banks))
	for _, bank := range Banks {
		out = append(out, bank.Country)
	}
	return out
}

// Lookup resolves country codes (case-insensitive) to banks; empty input
// selects every bank.
func Lookup(countries []string) ([]Bank, error) {
	if len(countries) == 0 {
		return slices.Clone(Banks), nil
	}
	out := make([]Bank, 0, len(countries))
	for _, raw := range countries {
		code := strings.ToUpper(strings.TrimSpace(raw))
		index := slices.IndexFunc(Banks, func(bank Bank) bool { return bank.Country == code })
		if index < 0 {
			return nil, fmt.Errorf("centralbank: unsupported country %q (supported: %s)",
				raw, strings.Join(Countries(), ","))
		}
		if !slices.ContainsFunc(out, func(bank Bank) bool { return bank.Country == code }) {
			out = append(out, Banks[index])
		}
	}
	slices.SortFunc(out, func(a, b Bank) int { return strings.Compare(a.Country, b.Country) })
	return out, nil
}
