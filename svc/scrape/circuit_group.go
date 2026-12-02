// circuit_group.go — fixed breaker group for Yahoo HTML page fetches.
package scrape

import (
	"context"

	gohttp "github.com/bizshuk/gosdk/v2/http"
)

const circuitGroupYahooWeb = "yahoo-web"

func yahooWebCircuitContext(ctx context.Context) context.Context {
	return gohttp.WithCircuitGroup(ctx, circuitGroupYahooWeb)
}
