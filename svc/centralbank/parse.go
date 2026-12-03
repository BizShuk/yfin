// parse.go — BIS WS_CBPOL CSV and 中央銀行 EG28D01 CSV parsers. Both return
// per-country observations in date order; non-numeric values (BIS NaN) are
// dropped.
package centralbank

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Observation is one dated policy rate value in percent.
type Observation struct {
	Date string // YYYY-MM-DD
	Rate float64
}

// ParseBIS reads `detail=dataonly&format=csv` output
// (FREQ,REF_AREA,TIME_PERIOD,OBS_VALUE) into observations keyed by REF_AREA.
func ParseBIS(body []byte) (map[string][]Observation, error) {
	records, err := readCSV(body)
	if err != nil {
		return nil, fmt.Errorf("centralbank: parse BIS csv: %w", err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("centralbank: parse BIS csv: empty body")
	}
	header := records[0]
	area, period, value := indexOf(header, "REF_AREA"), indexOf(header, "TIME_PERIOD"), indexOf(header, "OBS_VALUE")
	if area < 0 || period < 0 || value < 0 {
		return nil, fmt.Errorf("centralbank: parse BIS csv: missing REF_AREA/TIME_PERIOD/OBS_VALUE in header %v", header)
	}
	out := make(map[string][]Observation)
	for _, record := range records[1:] {
		if len(record) <= max(area, period, value) {
			continue
		}
		rate, ok := parseRate(record[value])
		if !ok {
			continue
		}
		if _, err := time.Parse(time.DateOnly, record[period]); err != nil {
			return nil, fmt.Errorf("centralbank: parse BIS csv: date %q: %w", record[period], err)
		}
		out[record[area]] = append(out[record[area]], Observation{Date: record[period], Rate: rate})
	}
	for code := range out {
		sortObservations(out[code])
	}
	return out, nil
}

// ParseCBC reads the 中央銀行 EG28D01 table ("日","重貼現(%)",...), one row
// per rate change with YYYYMMDD dates, and returns the rediscount rate.
func ParseCBC(body []byte) ([]Observation, error) {
	records, err := readCSV(body)
	if err != nil {
		return nil, fmt.Errorf("centralbank: parse CBC csv: %w", err)
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("centralbank: parse CBC csv: empty body")
	}
	date, rediscount := indexOf(records[0], "日"), indexOf(records[0], "重貼現(%)")
	if date < 0 || rediscount < 0 {
		return nil, fmt.Errorf("centralbank: parse CBC csv: missing 日/重貼現(%%) in header %v", records[0])
	}
	var out []Observation
	for _, record := range records[1:] {
		if len(record) <= max(date, rediscount) {
			continue
		}
		rate, ok := parseRate(record[rediscount])
		if !ok {
			continue
		}
		day, err := time.Parse("20060102", strings.TrimSpace(record[date]))
		if err != nil {
			return nil, fmt.Errorf("centralbank: parse CBC csv: date %q: %w", record[date], err)
		}
		out = append(out, Observation{Date: day.Format(time.DateOnly), Rate: rate})
	}
	sortObservations(out)
	return out, nil
}

func readCSV(body []byte) ([][]string, error) {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	reader := csv.NewReader(bytes.NewReader(body))
	reader.FieldsPerRecord = -1
	return reader.ReadAll()
}

func indexOf(header []string, name string) int {
	for i, column := range header {
		if strings.TrimSpace(column) == name {
			return i
		}
	}
	return -1
}

func parseRate(raw string) (float64, bool) {
	rate, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(rate) || math.IsInf(rate, 0) {
		return 0, false
	}
	return rate, true
}

func sortObservations(values []Observation) {
	sort.SliceStable(values, func(i, j int) bool { return values[i].Date < values[j].Date })
}
