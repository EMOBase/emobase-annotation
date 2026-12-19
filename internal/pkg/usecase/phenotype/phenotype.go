package phenotype

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/apperr"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/queryparser"
	"github.com/google/uuid"
)

type Repository interface {
	Add(ctx context.Context, slug, gene string, p entity.Phenotype) error
	FindByGene(ctx context.Context, slug, gene string) ([]entity.Phenotype, error)
	FindByID(ctx context.Context, slug, id string) (*entity.Phenotype, error)
	Delete(ctx context.Context, slug, id string) error
	Search(ctx context.Context, slug string, query map[string]any, from, size int) (*entity.PhenotypeGroupSearchResult, error)
}

// Images is what phenotypes need from the image use case.
type Images interface {
	Upload(ctx context.Context, slug string, files []io.ReadSeeker) ([]entity.ImageMetadata, error)
	Lookup(ctx context.Context, slug string, ids []string) ([]entity.ImageMetadata, error)
	Discard(ctx context.Context, slug string, ids []string) error
}

type UseCase struct {
	repo   Repository
	images Images
	now    func() time.Time
}

func New(repo Repository, images Images) *UseCase {
	return &UseCase{repo: repo, images: images, now: time.Now}
}

// Validate checks a phenotype submitted by a user.
func Validate(p entity.Phenotype) error {
	var problems []string
	blank := func(name, v string) {
		if strings.TrimSpace(v) == "" {
			problems = append(problems, name+" must not be blank")
		}
	}
	blank("gene", p.Gene)
	if p.Concentration == nil {
		problems = append(problems, "concentration must not be null")
	}
	blank("injectedStage", p.InjectedStage)
	blank("injectedStrain", p.InjectedStrain)
	if p.Reference == nil {
		problems = append(problems, "reference must not be null")
	} else {
		blank("reference.value", p.Reference.Value)
	}
	blank("description", p.Description)
	if len(p.Structures) == 0 {
		problems = append(problems, "structures must not be empty")
	}
	for i, s := range p.Structures {
		blank(fmt.Sprintf("structures[%d].termName", i), s.TermName)
	}
	if p.Penetrance == nil {
		problems = append(problems, "penetrance must not be null")
	}
	if p.ID != "" {
		problems = append(problems, "id must be null")
	}
	if len(p.ImageIDs) > 0 {
		problems = append(problems, "imageIds must be null")
	}
	if len(p.Images) > 0 {
		problems = append(problems, "images must be null")
	}
	if p.IBeetleTopic != "" {
		problems = append(problems, "iBeetleTopic must be null")
	}
	if p.IBeetleExperiment != "" {
		problems = append(problems, "iBeetleExperiment must be null")
	}
	if p.CreatedAt != nil {
		problems = append(problems, "createdAt must be null")
	}
	if len(problems) > 0 {
		return apperr.Validation("%s", strings.Join(problems, "; "))
	}
	return nil
}

// Create validates and stores a community phenotype with its images.
func (uc *UseCase) Create(ctx context.Context, slug string, p entity.Phenotype, files []io.ReadSeeker) (*entity.Phenotype, error) {
	if err := Validate(p); err != nil {
		return nil, err
	}
	var metadata []entity.ImageMetadata
	if len(files) > 0 {
		var err error
		if metadata, err = uc.images.Upload(ctx, slug, files); err != nil {
			return nil, err
		}
	}

	gene := p.Gene
	now := uc.now().UTC()
	p.ID = uuid.NewString()
	p.CreatedAt = &now
	p.Gene = ""
	p.ImageIDs = make([]string, len(metadata))
	for i, m := range metadata {
		p.ImageIDs[i] = m.ID
	}
	if err := uc.repo.Add(ctx, slug, gene, p); err != nil {
		_ = uc.images.Discard(ctx, slug, p.ImageIDs)
		return nil, err
	}

	p.ImageIDs = nil
	p.Images = metadata
	return &p, nil
}

func (uc *UseCase) FindByGene(ctx context.Context, slug, gene string) ([]entity.Phenotype, error) {
	if strings.TrimSpace(gene) == "" {
		return nil, apperr.Validation("gene must not be blank")
	}
	ps, err := uc.repo.FindByGene(ctx, slug, gene)
	if err != nil {
		return nil, err
	}
	if ps == nil {
		ps = []entity.Phenotype{}
	}
	if err := uc.fillImages(ctx, slug, ps); err != nil {
		return nil, err
	}
	return ps, nil
}

// Search parses the query string and returns the matching phenotype groups.
func (uc *UseCase) Search(ctx context.Context, slug, queryString string, penetrance float32, from, size int) (*entity.PhenotypeGroupSearchResult, error) {
	if strings.TrimSpace(queryString) == "" {
		return nil, apperr.Validation("query must not be blank")
	}
	if from < 0 || size < 0 || from+size > 10000 {
		return nil, apperr.Validation("from and size must be non-negative and from+size at most 10000")
	}
	q, err := queryparser.New(penetrance).Parse(queryString)
	if err != nil {
		return nil, apperr.Validation("query is invalid: %s", err)
	}
	res, err := uc.repo.Search(ctx, slug, q, from, size)
	if err != nil {
		return nil, err
	}
	for i := range res.Data {
		if err := uc.fillImages(ctx, slug, res.Data[i].Phenotypes); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// Delete removes a phenotype and discards its community images.
func (uc *UseCase) Delete(ctx context.Context, slug, id string) error {
	p, err := uc.repo.FindByID(ctx, slug, id)
	if err != nil {
		return err
	}
	if p != nil && len(p.ImageIDs) > 0 {
		if err := uc.images.Discard(ctx, slug, p.ImageIDs); err != nil {
			return err
		}
	}
	return uc.repo.Delete(ctx, slug, id)
}

// fillImages sets Images on phenotypes from their ImageIDs. The ids stay.
func (uc *UseCase) fillImages(ctx context.Context, slug string, ps []entity.Phenotype) error {
	seen := map[string]bool{}
	var ids []string
	for _, p := range ps {
		for _, id := range p.ImageIDs {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	metadata, err := uc.images.Lookup(ctx, slug, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]entity.ImageMetadata, len(metadata))
	for _, m := range metadata {
		byID[m.ID] = m
	}
	for i := range ps {
		for _, id := range ps[i].ImageIDs {
			if m, ok := byID[id]; ok {
				ps[i].Images = append(ps[i].Images, m)
			}
		}
	}
	return nil
}
