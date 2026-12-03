// errors.go — provider error classification exposed at the facade boundary,
// so consumers can branch on upstream status without importing utils/httpx.

package facade

import (
	"errors"
	"net/http"

	"github.com/bizshuk/yfin/utils/httpx"
)

// IsNotFound reports whether err wraps an upstream HTTP 404, meaning the
// provider does not know the requested symbol or resource. Retrying the same
// request cannot succeed.
func IsNotFound(err error) bool {
	var httpErr *httpx.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}
