package lethality

import (
	"bufio"
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/indexname"
)

type ElasticSearchRepository struct {
	es     *esx.Client
	prefix string
}

func New(es *esx.Client, prefix string) *ElasticSearchRepository {
	return &ElasticSearchRepository{es: es, prefix: prefix}
}

func (r *ElasticSearchRepository) IndexName(slug string) string {
	return indexname.Name(r.prefix, indexname.KindLethality, slug)
}

func (r *ElasticSearchRepository) EnsureIndex(ctx context.Context, slug string) error {
	return r.es.EnsureIndex(ctx, r.IndexName(slug), map[string]any{})
}

func (r *ElasticSearchRepository) Count(ctx context.Context, slug string) (int64, error) {
	return r.es.Count(ctx, r.IndexName(slug), nil)
}

// FindByIB returns the lethality of an iB number, or nil if there is none.
func (r *ElasticSearchRepository) FindByIB(ctx context.Context, slug, ib string) (*entity.Lethality, error) {
	var l entity.Lethality
	found, err := r.es.Get(ctx, r.IndexName(slug), ib, &l)
	if err != nil || !found {
		return nil, err
	}
	return &l, nil
}

// BulkLoadCSV loads iB lethality from a semicolon separated file with a header
// line: iB;dali11;dali22;dapi11;phase. Empty or non-numeric values stay -1.
func (r *ElasticSearchRepository) BulkLoadCSV(ctx context.Context, slug, path string, batch int) (int64, error) {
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
	first := true
	for sc.Scan() {
		line := strings.TrimPrefix(sc.Text(), "\uFEFF")
		if first {
			first = false
			continue // header
		}
		parts := strings.Split(line, ";")
		if len(parts) < 4 || strings.TrimSpace(parts[0]) == "" {
			continue
		}
		l := entity.UnknownLethality()
		set := func(dst *float32, s string) {
			if v, err := strconv.ParseFloat(strings.TrimSpace(s), 32); err == nil {
				*dst = float32(v)
			}
		}
		set(&l.Dali11, parts[1])
		set(&l.Dali22, parts[2])
		set(&l.Dapi11, parts[3])
		if err := w.Add(ctx, strings.TrimSpace(parts[0]), l); err != nil {
			return 0, err
		}
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return w.Close(ctx)
}
