// Tests `ParseEarningsDatesHTML` against the live Yahoo calendar/earnings table layout ("Earnings Date", "Surprise (%)"): symbol filter, nullable numeric cells, signed surprise, and US-Eastern timestamps converted to RFC3339.
package yahoo

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseEarningsDatesHTML(t *testing.T) {
	// Layout captured from finance.yahoo.com/calendar/earnings?symbol=D05.SI on 2026-12-03.
	html := []byte(`
<html><body><table>
  <tr><th>Symbol</th><th>Company</th><th>Earnings Date</th><th>EPS Estimate</th><th>Reported EPS</th><th>Surprise (%)</th></tr>
  <tr><td>D05.SI</td><td>DBS Group Holdings Ltd</td><td>February 15, 2027 at 5 AM EST</td><td>0.91</td><td>-</td><td>-</td></tr>
  <tr><td>D05.SI</td><td>DBS Group Holdings Ltd</td><td>November 4, 2026 at 5 PM EST</td><td>1.02</td><td>0.98</td><td>-4.18</td></tr>
  <tr><td>D05.SI</td><td>DBS Group Holdings Ltd</td><td>August 5, 2026 at 4:30 PM EDT</td><td>1.02</td><td>1.08</td><td>+5.62</td></tr>
  <tr><td>Z74.SI</td><td>Singtel</td><td>August 5, 2026 at 4 PM EDT</td><td>0.1</td><td>0.1</td><td>0</td></tr>
</table></body></html>`)

	rows, err := ParseEarningsDatesHTML(html, "D05.SI")
	require.NoError(t, err)
	require.Len(t, rows, 3)

	require.Equal(t, "2027-02-15T05:00:00-05:00", rows[0].Date)
	require.InDelta(t, 0.91, *rows[0].EPSEstimate, 0.001)
	require.Nil(t, rows[0].ReportedEPS) // "-" parses to nil
	require.Nil(t, rows[0].SurprisePct)

	require.Equal(t, "2026-11-04T17:00:00-05:00", rows[1].Date)
	require.InDelta(t, 0.98, *rows[1].ReportedEPS, 0.001)
	require.InDelta(t, -4.18, *rows[1].SurprisePct, 0.001)

	require.Equal(t, "2026-08-05T16:30:00-04:00", rows[2].Date)
	require.InDelta(t, 5.62, *rows[2].SurprisePct, 0.001)
}

func TestParseEarningsDatesHTMLRejectsUnknownDate(t *testing.T) {
	html := []byte(`<table>
  <tr><th>Symbol</th><th>Earnings Date</th><th>EPS Estimate</th></tr>
  <tr><td>D05.SI</td><td>2026/11/04</td><td>1.02</td></tr>
</table>`)

	_, err := ParseEarningsDatesHTML(html, "D05.SI")
	require.ErrorContains(t, err, "unrecognized earnings date")
}

func TestParseEarningsDatesHTMLNoCoverage(t *testing.T) {
	// Yahoo renders this message without a table for a symbol with no analyst coverage (5314.TWO, 2026-12-03).
	html := []byte(`<html><body><div><p>We couldn't find any results.</p></div></body></html>`)

	rows, err := ParseEarningsDatesHTML(html, "5314.TWO")
	require.NoError(t, err)
	require.Empty(t, rows)
}

func TestParseEarningsDatesHTMLMissingTable(t *testing.T) {
	_, err := ParseEarningsDatesHTML([]byte(`<html><body><p>Something else</p></body></html>`), "D05.SI")
	require.ErrorContains(t, err, "no rows found")
}
