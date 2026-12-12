package model

// TpexSheet is the per-security sheet of one TPEx endpoint for one session.
type TpexSheet struct {
	Endpoint string     `json:"endpoint"`
	Date     string     `json:"date"` // YYYYMMDD
	Fields   []string   `json:"fields"`
	Data     [][]string `json:"data"`
}
