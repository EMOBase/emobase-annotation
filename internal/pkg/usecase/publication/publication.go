package publication

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/apperr"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
)

type Repository interface {
	Create(ctx context.Context, slug string, p entity.Publication) (string, error)
	Delete(ctx context.Context, slug, id string) error
	FindByID(ctx context.Context, slug, id string) (*entity.Publication, error)
	FindByGene(ctx context.Context, slug, gene string) ([]entity.Publication, error)
}

type UseCase struct {
	repo Repository
	now  func() time.Time
}

func New(repo Repository) *UseCase { return &UseCase{repo: repo, now: time.Now} }

func (uc *UseCase) validate(p entity.Publication) error {
	var problems []string
	blank := func(name, v string) {
		if strings.TrimSpace(v) == "" {
			problems = append(problems, name+" must not be blank")
		}
	}
	if p.ID != "" {
		problems = append(problems, "id must be null")
	}
	blank("doi", p.DOI)
	blank("gene", p.Gene)
	if len(p.Authors) == 0 {
		problems = append(problems, "authors must not be empty")
	}
	for i, a := range p.Authors {
		blank(fmt.Sprintf("authors[%d].firstName", i), a.FirstName)
		blank(fmt.Sprintf("authors[%d].lastName", i), a.LastName)
	}
	blank("title", p.Title)
	blank("abstract", p.Abstract)
	blank("reference", p.Reference)
	if p.Year == nil {
		problems = append(problems, "year must not be null")
	} else if int(*p.Year) > uc.now().Year() {
		problems = append(problems, "year must not be in the future")
	}
	if len(problems) > 0 {
		return apperr.Validation("%s", strings.Join(problems, "; "))
	}
	return nil
}

// Create stores a publication. A gene can cite a DOI only once.
func (uc *UseCase) Create(ctx context.Context, slug string, p entity.Publication) (*entity.Publication, error) {
	if err := uc.validate(p); err != nil {
		return nil, err
	}
	existing, err := uc.repo.FindByGene(ctx, slug, p.Gene)
	if err != nil {
		return nil, err
	}
	for _, e := range existing {
		if e.DOI == p.DOI {
			return nil, apperr.Validation("DOI already exists")
		}
	}
	id, err := uc.repo.Create(ctx, slug, p)
	if err != nil {
		return nil, err
	}
	p.ID = id
	return &p, nil
}

func (uc *UseCase) Get(ctx context.Context, slug, id string) (*entity.Publication, error) {
	p, err := uc.repo.FindByID(ctx, slug, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, apperr.NotFound("Publication does not exist")
	}
	return p, nil
}

func (uc *UseCase) ByGene(ctx context.Context, slug, gene string) ([]entity.Publication, error) {
	ps, err := uc.repo.FindByGene(ctx, slug, gene)
	if ps == nil {
		ps = []entity.Publication{}
	}
	return ps, err
}

func (uc *UseCase) Delete(ctx context.Context, slug, id string) error {
	return uc.repo.Delete(ctx, slug, id)
}
