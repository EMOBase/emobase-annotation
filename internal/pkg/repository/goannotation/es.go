package goannotation

import (
	"context"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/gaf"
	"github.com/EMOBase/emobase-annotation/internal/pkg/indexname"
)

const maxResults = 10000

// ElasticSearchRepository keeps the annotations of every species in one index
// per data version; the species is a field.
type ElasticSearchRepository struct {
	es     *esx.Client
	prefix string
}

func New(es *esx.Client, prefix string) *ElasticSearchRepository {
	return &ElasticSearchRepository{es: es, prefix: prefix}
}

func (r *ElasticSearchRepository) IndexName(slug string) string {
	return indexname.Name(r.prefix, indexname.KindGOAnnotation, slug)
}

func (r *ElasticSearchRepository) EnsureIndex(ctx context.Context, slug string) error {
	return r.es.EnsureIndex(ctx, r.IndexName(slug), map[string]any{
		"mappings": map[string]any{"properties": map[string]any{
			"gene":    map[string]any{"type": "keyword"},
			"status":  map[string]any{"type": "keyword"},
			"species": map[string]any{"type": "keyword"},
		}},
	})
}

func (r *ElasticSearchRepository) CountBySpecies(ctx context.Context, slug, species string) (int64, error) {
	return r.es.Count(ctx, r.IndexName(slug), map[string]any{"term": map[string]any{"species": species}})
}

func (r *ElasticSearchRepository) find(ctx context.Context, slug string, query map[string]any) ([]entity.GOAnnotation, error) {
	res, err := esx.Search[entity.GOAnnotationDoc](ctx, r.es, []string{r.IndexName(slug)}, map[string]any{
		"size": maxResults, "query": query,
	})
	if err != nil {
		return nil, err
	}
	out := make([]entity.GOAnnotation, 0, len(res.Hits.Hits))
	for _, h := range res.Hits.Hits {
		a := h.Source.GOAnnotation
		a.ID = h.ID
		out = append(out, a)
	}
	return out, nil
}

// FindByGenes returns the annotations of the genes, whatever their species.
func (r *ElasticSearchRepository) FindByGenes(ctx context.Context, slug string, genes []string) ([]entity.GOAnnotation, error) {
	return r.find(ctx, slug, map[string]any{"terms": map[string]any{"gene": genes}})
}

// FindByStatus returns the annotations of one species with one of the statuses.
func (r *ElasticSearchRepository) FindByStatus(ctx context.Context, slug, species string, statuses ...entity.GOStatus) ([]entity.GOAnnotation, error) {
	return r.find(ctx, slug, map[string]any{"bool": map[string]any{"filter": []any{
		map[string]any{"term": map[string]any{"species": species}},
		map[string]any{"terms": map[string]any{"status": statuses}},
	}}})
}

// Create stores one annotation of the species and returns its id.
func (r *ElasticSearchRepository) Create(ctx context.Context, slug, species string, a entity.GOAnnotation) (string, error) {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return "", err
	}
	a.ID = ""
	return r.es.Index(ctx, r.IndexName(slug), "", entity.GOAnnotationDoc{GOAnnotation: a, Species: species}, true)
}

// Update applies partial updates by id. An annotation whose status is
// TO_BE_DELETED is deleted instead. Only annotations of the species are
// touched; the others are skipped.
func (r *ElasticSearchRepository) Update(ctx context.Context, slug, species string, anns []entity.GOAnnotation) error {
	for _, a := range anns {
		id := a.ID
		if a.Status == entity.GOToBeDeleted {
			if err := r.deleteOf(ctx, slug, species, id); err != nil {
				return err
			}
			continue
		}
		a.ID = ""
		if err := r.updateOf(ctx, slug, species, id, a); err != nil {
			return err
		}
	}
	return nil
}

func (r *ElasticSearchRepository) ofSpecies(ctx context.Context, slug, species, id string) (bool, error) {
	var d entity.GOAnnotationDoc
	found, err := r.es.Get(ctx, r.IndexName(slug), id, &d)
	return found && d.Species == species, err
}

func (r *ElasticSearchRepository) deleteOf(ctx context.Context, slug, species, id string) error {
	ok, err := r.ofSpecies(ctx, slug, species, id)
	if err != nil || !ok {
		return err
	}
	return r.es.Delete(ctx, r.IndexName(slug), id)
}

func (r *ElasticSearchRepository) updateOf(ctx context.Context, slug, species, id string, patch entity.GOAnnotation) error {
	ok, err := r.ofSpecies(ctx, slug, species, id)
	if err != nil || !ok {
		return err
	}
	return r.es.Update(ctx, r.IndexName(slug), id, map[string]any{"doc": patch})
}

// BulkLoadGAF loads an official GAF file as OFFICIAL annotations of a species.
func (r *ElasticSearchRepository) BulkLoadGAF(ctx context.Context, slug, species, path string, batch int) (int64, error) {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return 0, err
	}
	f, err := gaf.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	w := r.es.NewBulkWriter(r.IndexName(slug), batch)
	err = gaf.Parse(f, func(rec entity.GAFRecord) error {
		return w.Add(ctx, "", entity.GOAnnotationDoc{GOAnnotation: entity.FromGAF(rec), Species: species})
	})
	if err != nil {
		return 0, err
	}
	return w.Close(ctx)
}
