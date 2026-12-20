package entity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Year is a publication year. It is written as a number, and read from a number
// or from text such as "2008": the Java publication service stored the year as
// text in Elasticsearch, and those documents are still in use.
type Year int

func (y *Year) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if string(b) == "null" {
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return fmt.Errorf("invalid year %q", s)
		}
		*y = Year(n)
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*y = Year(n)
	return nil
}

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
	Year      *Year    `json:"year"`
}
