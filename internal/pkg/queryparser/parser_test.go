package queryparser

import (
	"encoding/json"
	"strings"
	"testing"
)

func tokens(q string) []string {
	t := NewTokenizer(q)
	var out []string
	for tok := t.Next(); tok.Type != END; tok = t.Next() {
		out = append(out, tok.String())
	}
	return out
}

func TestTokenizer(t *testing.T) {
	cases := map[string]string{
		"leg":                  "PHRASE(leg)",
		"head size  decreased": "PHRASE(head size decreased)",
		"leg OR wing":          "PHRASE(leg) OR PHRASE(wing)",
		"(head -smaller OR leg) AND NOT wing closed":                 "LPAREN PHRASE(head -smaller) OR PHRASE(leg) RPAREN AND NOT PHRASE(wing closed)",
		"leg (shortened | not present) OR (leg AND NOT wing closed)": "PHRASE(leg) LPAREN PHRASE(shortened | not present) RPAREN OR LPAREN PHRASE(leg) AND NOT PHRASE(wing closed) RPAREN",
		"": "",
	}
	for in, want := range cases {
		if got := strings.Join(tokens(in), " "); got != want {
			t.Errorf("tokens(%q)\n got  %s\n want %s", in, got, want)
		}
	}
}

func parse(t *testing.T, q string) string {
	t.Helper()
	p := New(0.5)
	p.StableInnerHitKeys = true
	out, err := p.Parse(q)
	if err != nil {
		t.Fatalf("Parse(%q): %v", q, err)
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func TestParseStructure(t *testing.T) {
	got := parse(t, "a AND NOT b OR c")
	// OR is the loosest operator: (a AND NOT b) OR c.
	if !strings.HasPrefix(got, `{"bool":{"should":[{"bool":{"must":[`) {
		t.Errorf("unexpected structure: %s", got)
	}
	if !strings.Contains(got, `"must_not"`) {
		t.Errorf("missing must_not: %s", got)
	}
}

func TestParsePhrase(t *testing.T) {
	got := parse(t, "head size")
	for _, want := range []string{
		`"path":"phenotypes"`,
		`"query":"head size"`,
		`"phenotypes.penetrance":{"gte":0.5}`,
		`"analyzer":"phenotype_search_analyzer"`,
		`"inner_hits":{"name":"head size","size":100}`,
		`"boost":1000`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestParseErrors(t *testing.T) {
	for _, q := range []string{"", "(a", "AND a", "a AND", "NOT"} {
		if _, err := New(0.5).Parse(q); err == nil {
			t.Errorf("Parse(%q) should fail", q)
		} else if _, ok := err.(*ParseError); !ok {
			t.Errorf("Parse(%q): want *ParseError, got %T", q, err)
		}
	}
}
