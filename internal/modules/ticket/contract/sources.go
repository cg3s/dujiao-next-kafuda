package contract

// SourceQuery is constructed by the ticket service after authentication.
// ID is a canonical record identifier for re-reading a linked record.
type SourceQuery struct {
	UserID         uint
	Type           string
	Reference      string
	ID             uint
	Page, PageSize int
	IncludeFinance bool
}

type SourceField struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Source struct {
	ID        uint          `json:"-"`
	Type      string        `json:"type"`
	Reference string        `json:"reference"`
	Title     string        `json:"title"`
	Fields    []SourceField `json:"fields"`
}

type SourcePage struct {
	Items []Source `json:"items"`
	Total int64    `json:"total"`
}
