// tables.go — handling of responses that group rows under `tables`: picking
// the per-security sheet and rejecting payloads without rows, so an
// unpublished session is never mistaken for (or cached as) data.
package twse

import (
	"net/url"
	"slices"
	"strings"

	"github.com/bizshuk/yfin/model"
)

// promoteTable moves the first sheet that has a column named requiredField and at
// least one row into response.Fields/Data and returns the other sheets. A
// response that already has top-level rows is left alone.
func promoteTable(response *model.Response, tables []model.Table, requiredField string) ([]model.Table, error) {
	if len(response.Data) > 0 {
		return tables, nil
	}
	index := slices.IndexFunc(tables, func(table model.Table) bool {
		return len(table.Data) > 0 && slices.ContainsFunc(table.Fields, func(field string) bool {
			return strings.TrimSpace(field) == requiredField
		})
	})
	if index < 0 {
		return nil, ErrNoData
	}
	response.Title = tables[index].Title
	response.Fields = tables[index].Fields
	response.Data = tables[index].Data
	response.Notes = tables[index].Notes
	return slices.Delete(slices.Clone(tables), index, index+1), nil
}

// queryWithDefaults builds a query whose defaults a caller option replaces;
// TWSE answers HTTP 500 when a parameter is repeated.
func queryWithDefaults(date string, defaults map[string]string, opts url.Values) url.Values {
	q := url.Values{"date": {date}}
	for key, value := range defaults {
		q.Set(key, value)
	}
	for key, values := range opts {
		q[key] = slices.Clone(values)
	}
	return q
}
