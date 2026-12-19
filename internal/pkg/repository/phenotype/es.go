package phenotype

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/indexname"
)

// ElasticSearchRepository stores one PhenotypeGroup document per gene, with
// the gene's phenotypes nested in it, in one index per data version.
type ElasticSearchRepository struct {
	es           *esx.Client
	prefix       string
	synonymsFile string
}

// New: synonymsFile lists one synonym rule per line and feeds the search
// analyzer of every phenotype index created from now on. It may not exist.
func New(es *esx.Client, prefix, synonymsFile string) *ElasticSearchRepository {
	return &ElasticSearchRepository{es: es, prefix: prefix, synonymsFile: synonymsFile}
}

func (r *ElasticSearchRepository) IndexName(slug string) string {
	return indexname.Name(r.prefix, indexname.KindPhenotypes, slug)
}

func (r *ElasticSearchRepository) synonyms() []string {
	b, err := os.ReadFile(r.synonymsFile)
	if err != nil {
		return nil
	}
	var rules []string
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			rules = append(rules, line)
		}
	}
	return rules
}

func (r *ElasticSearchRepository) indexBody() map[string]any {
	filters := []string{"lowercase"}
	analysisFilter := map[string]any{}
	if rules := r.synonyms(); len(rules) > 0 {
		filters = append(filters, "synonym_filter")
		analysisFilter["synonym_filter"] = map[string]any{"type": "synonym_graph", "synonyms": rules}
	}
	return map[string]any{
		"settings": map[string]any{"analysis": map[string]any{
			"filter": analysisFilter,
			"analyzer": map[string]any{"phenotype_search_analyzer": map[string]any{
				"type": "custom", "tokenizer": "standard", "filter": filters,
			}},
		}},
		"mappings": map[string]any{"properties": map[string]any{
			"gene": map[string]any{"type": "keyword"},
			"phenotypes": map[string]any{"type": "nested", "properties": map[string]any{
				"id":         map[string]any{"type": "keyword"},
				"penetrance": map[string]any{"type": "float"},
			}},
		}},
	}
}

// EnsureIndex creates the version's index if it does not exist yet.
func (r *ElasticSearchRepository) EnsureIndex(ctx context.Context, slug string) error {
	return r.es.EnsureIndex(ctx, r.IndexName(slug), r.indexBody())
}

func (r *ElasticSearchRepository) Count(ctx context.Context, slug string) (int64, error) {
	return r.es.Count(ctx, r.IndexName(slug), nil)
}

// Add appends a phenotype to its gene's group, creating the group if needed.
func (r *ElasticSearchRepository) Add(ctx context.Context, slug, gene string, p entity.Phenotype) error {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return err
	}
	return r.es.Update(ctx, r.IndexName(slug), gene, map[string]any{
		"script": map[string]any{
			"lang":   "painless",
			"source": "if (ctx._source.phenotypes == null) { ctx._source.phenotypes = new ArrayList(); } ctx._source.phenotypes.add(params.phenotype)",
			"params": map[string]any{"phenotype": p},
		},
		"upsert": entity.PhenotypeGroup{Gene: gene, Phenotypes: []entity.Phenotype{p}},
	})
}

// FindByGene returns the gene's phenotypes; none if the gene or index is
// missing.
func (r *ElasticSearchRepository) FindByGene(ctx context.Context, slug, gene string) ([]entity.Phenotype, error) {
	var group entity.PhenotypeGroup
	found, err := r.es.Get(ctx, r.IndexName(slug), gene, &group)
	if err != nil || !found {
		return nil, err
	}
	return group.Phenotypes, nil
}

// FindByID returns a phenotype by id, or nil.
func (r *ElasticSearchRepository) FindByID(ctx context.Context, slug, id string) (*entity.Phenotype, error) {
	res, err := esx.Search[entity.PhenotypeGroup](ctx, r.es, []string{r.IndexName(slug)}, map[string]any{
		"size":  1,
		"query": idQuery(id),
	})
	if err != nil {
		return nil, err
	}
	for _, hit := range res.Hits.Hits {
		for _, p := range hit.Source.Phenotypes {
			if p.ID == id {
				return &p, nil
			}
		}
	}
	return nil, nil
}

func idQuery(id string) map[string]any {
	return map[string]any{"nested": map[string]any{
		"path":  "phenotypes",
		"query": map[string]any{"term": map[string]any{"phenotypes.id": id}},
	}}
}

// Delete removes a phenotype from its group.
func (r *ElasticSearchRepository) Delete(ctx context.Context, slug, id string) error {
	return r.es.UpdateByQuery(ctx, r.IndexName(slug), map[string]any{
		"query": idQuery(id),
		"script": map[string]any{
			"lang":   "painless",
			"source": "ctx._source.phenotypes.removeIf(p -> p.id == params.id)",
			"params": map[string]any{"id": id},
		},
	})
}

// Search runs an already parsed query. Each hit is a gene with the phenotypes
// that matched, taken from the inner hits.
func (r *ElasticSearchRepository) Search(ctx context.Context, slug string, query map[string]any, from, size int) (*entity.PhenotypeGroupSearchResult, error) {
	res, err := esx.Search[entity.PhenotypeGroup](ctx, r.es, []string{r.IndexName(slug)}, map[string]any{
		"from":             from,
		"size":             size,
		"track_total_hits": true,
		"_source":          map[string]any{"includes": []string{"gene"}},
		"query":            query,
	})
	if err != nil {
		return nil, err
	}
	out := &entity.PhenotypeGroupSearchResult{Total: res.Hits.Total.Value, Data: []entity.PhenotypeGroup{}}
	for _, hit := range res.Hits.Hits {
		group := entity.PhenotypeGroup{Gene: hit.Source.Gene, Phenotypes: []entity.Phenotype{}}
		seen := map[string]bool{}
		for _, inner := range hit.InnerHits {
			for _, ih := range inner.Hits.Hits {
				var p entity.Phenotype
				if err := json.Unmarshal(ih.Source, &p); err != nil {
					return nil, err
				}
				if seen[p.ID] {
					continue
				}
				seen[p.ID] = true
				group.Phenotypes = append(group.Phenotypes, p)
			}
		}
		out.Data = append(out.Data, group)
	}
	return out, nil
}

// BulkLoadNDJSON loads gene groups from a file with one PhenotypeGroup JSON
// object per line. Returns the number of groups written.
func (r *ElasticSearchRepository) BulkLoadNDJSON(ctx context.Context, slug, path string, batch int) (int64, error) {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return 0, err
	}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return 0, err
	}
	defer f.Close()
	w := r.es.NewBulkWriter(r.IndexName(slug), batch)
	dec := json.NewDecoder(f)
	for dec.More() {
		var g entity.PhenotypeGroup
		if err := dec.Decode(&g); err != nil {
			return 0, err
		}
		if err := w.Add(ctx, g.Gene, g); err != nil {
			return 0, err
		}
	}
	return w.Close(ctx)
}

// Now is replaceable in tests.
var Now = time.Now
