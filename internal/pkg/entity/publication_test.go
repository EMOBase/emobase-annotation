package entity

import (
	"encoding/json"
	"testing"
)

func TestPublicationYearReadsNumberAndText(t *testing.T) {
	cases := []struct {
		name, in string
		want     *Year
	}{
		{"number", `{"year": 2008}`, yearPtr(2008)},
		{"text, as the Java service stored it", `{"year": "2008"}`, yearPtr(2008)},
		{"null", `{"year": null}`, nil},
		{"missing", `{}`, nil},
	}
	for _, c := range cases {
		var p Publication
		if err := json.Unmarshal([]byte(c.in), &p); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		switch {
		case c.want == nil && p.Year != nil:
			t.Errorf("%s: year = %d, want none", c.name, *p.Year)
		case c.want != nil && (p.Year == nil || *p.Year != *c.want):
			t.Errorf("%s: year = %v, want %d", c.name, p.Year, *c.want)
		}
	}
}

func TestPublicationYearIsWrittenAsNumber(t *testing.T) {
	out, err := json.Marshal(Publication{Year: yearPtr(2008)})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["year"].(float64); !ok {
		t.Errorf("year serialised as %T (%s), want a number", m["year"], out)
	}
}

func TestPublicationYearRejectsText(t *testing.T) {
	var p Publication
	if err := json.Unmarshal([]byte(`{"year": "soon"}`), &p); err == nil {
		t.Error("expected an error for a non-numeric year")
	}
}

func yearPtr(n int) *Year { y := Year(n); return &y }
