package facade

import (
	"errors"
	"fmt"
	"testing"

	"github.com/bizshuk/yfin/utils/httpx"
)

func TestIsNotFound(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"plain", errors.New("boom"), false},
		{"wrapped 404", fmt.Errorf("failed to fetch bars: %w", httpx.NewHTTPError(404, "Not Found", nil)), true},
		{"wrapped 429", fmt.Errorf("failed to fetch bars: %w", httpx.NewHTTPError(429, "Too Many Requests", nil)), false},
	}
	for _, tc := range cases {
		if got := IsNotFound(tc.err); got != tc.want {
			t.Errorf("%s: IsNotFound = %v, want %v", tc.name, got, tc.want)
		}
	}
}
