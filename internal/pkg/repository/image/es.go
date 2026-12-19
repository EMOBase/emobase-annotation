package image

import (
	"bufio"
	"context"
	"os"
	"strings"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/indexname"
)

const maxResults = 10000

// ElasticSearchRepository keeps image metadata, iBeetle and community images
// together in one index per data version, told apart by their source.
type ElasticSearchRepository struct {
	es     *esx.Client
	prefix string
}

func New(es *esx.Client, prefix string) *ElasticSearchRepository {
	return &ElasticSearchRepository{es: es, prefix: prefix}
}

func (r *ElasticSearchRepository) IndexName(slug string) string {
	return indexname.Name(r.prefix, indexname.KindImages, slug)
}

func (r *ElasticSearchRepository) EnsureIndex(ctx context.Context, slug string) error {
	return r.es.EnsureIndex(ctx, r.IndexName(slug), map[string]any{
		"mappings": map[string]any{"properties": map[string]any{
			"id":        map[string]any{"type": "keyword"},
			"status":    map[string]any{"type": "keyword"},
			"source":    map[string]any{"type": "keyword"},
			"filepath":  map[string]any{"type": "keyword", "index": false},
			"watermark": map[string]any{"type": "keyword", "index": false},
		}},
	})
}

func (r *ElasticSearchRepository) CountBySource(ctx context.Context, slug, source string) (int64, error) {
	return r.es.Count(ctx, r.IndexName(slug), map[string]any{"term": map[string]any{"source": source}})
}

func (r *ElasticSearchRepository) search(ctx context.Context, slug string, query map[string]any, from, size int) ([]entity.ImageDoc, error) {
	res, err := esx.Search[entity.ImageDoc](ctx, r.es, []string{r.IndexName(slug)}, map[string]any{
		"from": from, "size": size, "query": query,
	})
	if err != nil {
		return nil, err
	}
	docs := make([]entity.ImageDoc, 0, len(res.Hits.Hits))
	for _, h := range res.Hits.Hits {
		d := h.Source
		d.ID = h.ID
		docs = append(docs, d)
	}
	return docs, nil
}

func idsQuery(ids []string) map[string]any {
	return map[string]any{"ids": map[string]any{"values": ids}}
}

func (r *ElasticSearchRepository) FindByIDs(ctx context.Context, slug string, ids []string) ([]entity.ImageDoc, error) {
	return r.search(ctx, slug, idsQuery(ids), 0, maxResults)
}

func (r *ElasticSearchRepository) findCommunity(ctx context.Context, slug string, ids []string) ([]entity.ImageDoc, error) {
	return r.search(ctx, slug, map[string]any{"bool": map[string]any{"filter": []any{
		idsQuery(ids),
		map[string]any{"term": map[string]any{"source": entity.ImageSourceCommunity}},
	}}}, 0, maxResults)
}

func (r *ElasticSearchRepository) FindPending(ctx context.Context, slug string, from, size int) ([]entity.ImageDoc, error) {
	return r.search(ctx, slug, map[string]any{"bool": map[string]any{"filter": []any{
		map[string]any{"term": map[string]any{"source": entity.ImageSourceCommunity}},
		map[string]any{"term": map[string]any{"status": entity.ImagePending}},
	}}}, from, size)
}

// CreateCommunity stores new pending community images.
func (r *ElasticSearchRepository) CreateCommunity(ctx context.Context, slug string, docs []entity.ImageDoc) error {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return err
	}
	w := r.es.NewBulkWriter(r.IndexName(slug), 0)
	for _, d := range docs {
		d.Source = entity.ImageSourceCommunity
		d.Status = entity.ImagePending
		if err := w.Add(ctx, d.ID, d); err != nil {
			return err
		}
	}
	_, err := w.Close(ctx)
	return err
}

func (r *ElasticSearchRepository) Approve(ctx context.Context, slug string, ids []string) error {
	return r.es.UpdateByQuery(ctx, r.IndexName(slug), map[string]any{
		"query": map[string]any{"bool": map[string]any{"filter": []any{
			idsQuery(ids),
			map[string]any{"term": map[string]any{"source": entity.ImageSourceCommunity}},
		}}},
		"script": map[string]any{"lang": "painless", "source": "ctx._source.status = 'APPROVED'"},
	})
}

// FindCommunityByIDs returns the community images among ids.
func (r *ElasticSearchRepository) FindCommunityByIDs(ctx context.Context, slug string, ids []string) ([]entity.ImageDoc, error) {
	return r.findCommunity(ctx, slug, ids)
}

// DeleteCommunity removes the community images among ids from the index.
func (r *ElasticSearchRepository) DeleteCommunity(ctx context.Context, slug string, ids []string) error {
	return r.es.DeleteByQuery(ctx, r.IndexName(slug), map[string]any{"bool": map[string]any{"filter": []any{
		idsQuery(ids),
		map[string]any{"term": map[string]any{"source": entity.ImageSourceCommunity}},
	}}})
}

// BulkLoadIBeetleTSV loads approved iBeetle images from a tab separated file:
// id, relative path, optional watermark. Lines starting with # are skipped.
func (r *ElasticSearchRepository) BulkLoadIBeetleTSV(ctx context.Context, slug, path string, batch int) (int64, error) {
	if err := r.EnsureIndex(ctx, slug); err != nil {
		return 0, err
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	w := r.es.NewBulkWriter(r.IndexName(slug), batch)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 2 {
			continue
		}
		d := entity.ImageDoc{
			ID:       strings.TrimSpace(cols[0]),
			Filepath: strings.TrimSpace(cols[1]),
			Status:   entity.ImageApproved,
			Source:   entity.ImageSourceIBeetle,
		}
		if len(cols) > 2 {
			d.Watermark = strings.TrimSpace(cols[2])
		}
		if err := w.Add(ctx, d.ID, d); err != nil {
			return 0, err
		}
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return w.Close(ctx)
}
