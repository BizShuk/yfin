package model

// MopsSummary is one MOPS 彙總報表 page (e.g. t163sb20 現金流量表彙總):
// every company of one market for one fiscal quarter. Cells are the
// published strings, unscaled (amounts are 仟元); consumers own parsing.
type MopsSummary struct {
	Report string      `json:"report"`
	Market string      `json:"market"`
	Year   int         `json:"year"`
	Season int         `json:"season"`
	Tables []MopsTable `json:"tables"`
}

// MopsTable is one industry layout table inside a summary page.
type MopsTable struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}
