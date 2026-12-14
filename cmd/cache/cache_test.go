package cache

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseAge(t *testing.T) {
	age, err := parseAge("365d")
	require.NoError(t, err)
	require.Equal(t, 365*24*time.Hour, age)

	age, err = parseAge("36h")
	require.NoError(t, err)
	require.Equal(t, 36*time.Hour, age)

	for _, bad := range []string{"", "0d", "-1d", "xd", "soon"} {
		_, err := parseAge(bad)
		require.Error(t, err, bad)
	}
}
