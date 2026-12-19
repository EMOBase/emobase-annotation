package publication

import (
	"context"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/indexname"
)

const maxResults = 10000

type ElasticSearchRepository struct {
	es     *esx.Client
	prefix string
}

func New(es *esx.Client, prefix string) *ElasticSearchRepository {
	return &ElasticSearchRepository{es: es, prefix: prefix}
}

func (r *ElasticSearchRepository) IndexName(slug string) string {
	return indexname.Name(r.prefix, indexname.KindPublications, slug)
}

func (r *ElasticSearchRepository) EnsureIndex(ctx context.Context, slug string) error {
	return r.es.EnsureIndex(ctx, r.IndexName(slug), map[string]any{
		"mappings": map[string]any{"properties": map[string]any{
			"gene": map[string]any{"type": "keyword"},
			"doi":  map[string]any{"type": "keyword"},
			"year": map[string]any{"type": "integer"},
		}},
	})
}

func (r *ElasticSearchRepository) Create(ctx context.Context, slug string, p entity.Publication) (string, error) {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return "", err
	}
	p.ID = ""
	return r.es.Index(ctx, r.IndexName(slug), "", p, true)
}

func (r *ElasticSearchRepository) Delete(ctx context.Context, slug, id string) error {
	return r.es.Delete(ctx, r.IndexName(slug), id)
}

// FindByID returns the publication, or nil.
func (r *ElasticSearchRepository) FindByID(ctx context.Context, slug, id string) (*entity.Publication, error) {
	var p entity.Publication
	found, err := r.es.Get(ctx, r.IndexName(slug), id, &p)
	if err != nil || !found {
		return nil, err
	}
	p.ID = id
	return &p, nil
}

func (r *ElasticSearchRepository) FindByGene(ctx context.Context, slug, gene string) ([]entity.Publication, error) {
	res, err := esx.Search[entity.Publication](ctx, r.es, []string{r.IndexName(slug)}, map[string]any{
		"size":  maxResults,
		"query": map[string]any{"term": map[string]any{"gene": gene}},
	})
	if err != nil {
		return nil, err
	}
	out := make([]entity.Publication, 0, len(res.Hits.Hits))
	for _, h := range res.Hits.Hits {
		p := h.Source
		p.ID = h.ID
		out = append(out, p)
	}
	return out, nil
}
