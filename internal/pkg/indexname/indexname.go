// Package indexname derives Elasticsearch index names. The version slug must
// equal the genomics service's indexname.FromVersionName, so a version maps to
// the same slug in both services.
package indexname

import (
	"regexp"
	"strings"
)

// Kinds of index. Each exists once per data version.
const (
	KindPhenotypes   = "phenotypes"
	KindLethality    = "lethality"
	KindGOAnnotation = "goannotations"
	KindImages       = "images"
	KindPublications = "publications"
)

// Characters Elasticsearch forbids anywhere in an index name:
// \, /, *, ?, ", <, >, |, ` ` (space), ,, #
var invalidChars = regexp.MustCompile(`[\\/*?"<>|,# ]+`)

// FromVersionName converts a version name into a value safe to embed in an
// index name: lowercased, runs of forbidden characters collapsed to a single
// underscore, and leading -/_/+ trimmed since Elasticsearch rejects those as
// the first character.
func FromVersionName(name string) string {
	out := invalidChars.ReplaceAllString(strings.ToLower(name), "_")
	return strings.TrimLeft(out, "-_+")
}

// Name returns {prefix}-{kind}-{slug}. The kinds are fixed words, so two
// (kind, slug) pairs never produce the same name.
func Name(prefix, kind, slug string) string {
	return prefix + "-" + kind + "-" + slug
}
