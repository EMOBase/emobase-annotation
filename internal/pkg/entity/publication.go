package entity

type Author struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
}

type Publication struct {
	ID        string   `json:"id,omitempty"`
	DOI       string   `json:"doi"`
	Gene      string   `json:"gene"`
	Authors   []Author `json:"authors"`
	PMID      string   `json:"pmid,omitempty"`
	Title     string   `json:"title"`
	Abstract  string   `json:"abstract"`
	Reference string   `json:"reference"`
	Journal   string   `json:"journal,omitempty"`
	Year      *int     `json:"year"`
}
