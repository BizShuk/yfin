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

// MopsCashFlow is one company's MOPS t164sb05 cash flow statement for one
// fiscal quarter. Cells in ReportList are the published YTD strings
// (amounts are 仟元, indented with \u3000); consumers own parsing.
type MopsCashFlow struct {
	CompanyID  string      `json:"companyId"`
	Year       int         `json:"year"`
	Season     int         `json:"season"`
	ReportType string      `json:"reportType"`
	Titles     []MopsTitle `json:"titles"`
	ReportList [][]string  `json:"reportList"`
}

// MopsTitle represents one column header entry in MOPS t164sb05 titles.
type MopsTitle struct {
	Main string      `json:"main"`
	Sub  []MopsTitle `json:"sub,omitempty"`
}
