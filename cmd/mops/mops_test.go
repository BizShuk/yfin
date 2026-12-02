package mops

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestQuarterRangeCrossesYears(t *testing.T) {
	from, err := parseQuarter("2025q3")
	require.NoError(t, err)
	to, err := parseQuarter("2026Q2")
	require.NoError(t, err)
	require.Equal(t, []quarter{{2025, 3}, {2025, 4}, {2026, 1}, {2026, 2}}, quarterRange(from, to))
	_, err = parseQuarter("2026Q5")
	require.Error(t, err)
}
