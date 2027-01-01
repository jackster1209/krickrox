package engine

type Lookup struct {
	Field    string   `json:"field" enum:"account,receiver"`
	Query    string   `json:"query,omitempty" maxLength:"128"`
	Offset   int      `json:"offset,omitempty" minimum:"0" maximum:"1000000"`
	Selected []string `json:"selected,omitempty" maxItems:"64"`
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type Options struct {
	Rows     []Option `json:"rows"`
	Selected []Option `json:"selected"`
	More     bool     `json:"more"`
}
