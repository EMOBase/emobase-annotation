package goannotation

import (
	"context"
	"strings"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/apperr"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
)

type Repository interface {
	Create(ctx context.Context, slug, species string, a entity.GOAnnotation) (string, error)
	FindByGenes(ctx context.Context, slug string, genes []string) ([]entity.GOAnnotation, error)
	FindByStatus(ctx context.Context, slug, species string, statuses ...entity.GOStatus) ([]entity.GOAnnotation, error)
	Update(ctx context.Context, slug, species string, anns []entity.GOAnnotation) error
}

type UseCase struct {
	repo          Repository
	targetSpecies string
	targetTaxon   string
	now           func() time.Time
}

// New: targetSpecies is the species users annotate, and targetTaxon its NCBI
// taxon id.
func New(repo Repository, targetSpecies, targetTaxon string) *UseCase {
	return &UseCase{repo: repo, targetSpecies: targetSpecies, targetTaxon: targetTaxon, now: time.Now}
}

func blank(problems *[]string, name, v string) {
	if strings.TrimSpace(v) == "" {
		*problems = append(*problems, name+" must not be blank")
	}
}

func ValidateCreate(a entity.GOAnnotation) error {
	var p []string
	if a.ID != "" {
		p = append(p, "id must be null")
	}
	blank(&p, "gene", a.Gene)
	if a.Status != "" {
		p = append(p, "status must be null")
	}
	if a.Term == nil {
		p = append(p, "term must not be null")
	} else {
		blank(&p, "term.id", a.Term.ID)
		blank(&p, "term.name", a.Term.Name)
		blank(&p, "term.aspect", a.Term.Aspect)
	}
	blank(&p, "geneProduct", a.GeneProduct)
	blank(&p, "evidence", a.Evidence)
	blank(&p, "reference", a.Reference)
	blank(&p, "lab", a.Lab)
	if len(p) > 0 {
		return apperr.Validation("%s", strings.Join(p, "; "))
	}
	return nil
}

// CreateUnreviewed stores a user-submitted annotation of the target species.
func (uc *UseCase) CreateUnreviewed(ctx context.Context, slug string, a entity.GOAnnotation) (*entity.GOAnnotation, error) {
	if err := ValidateCreate(a); err != nil {
		return nil, err
	}
	a.Status = entity.GOUnreviewed
	a.Date = uc.now().Format("20060102")
	a.Taxon = "taxon:" + uc.targetTaxon
	id, err := uc.repo.Create(ctx, slug, uc.targetSpecies, a)
	if err != nil {
		return nil, err
	}
	a.ID = id
	return &a, nil
}

// ByGenes returns the annotations of a comma separated list of genes, whatever
// their species.
func (uc *UseCase) ByGenes(ctx context.Context, slug, commaSeparated string) ([]entity.GOAnnotation, error) {
	var genes []string
	for _, g := range strings.Split(commaSeparated, ",") {
		if g = strings.TrimSpace(g); g != "" {
			genes = append(genes, g)
		}
	}
	if len(genes) == 0 {
		return []entity.GOAnnotation{}, nil
	}
	return uc.repo.FindByGenes(ctx, slug, genes)
}

func (uc *UseCase) ForInternalReview(ctx context.Context, slug string) ([]entity.GOAnnotation, error) {
	return uc.repo.FindByStatus(ctx, slug, uc.targetSpecies, entity.GOUnreviewed)
}

// Update changes annotations of the target species by id. TO_BE_DELETED
// deletes.
func (uc *UseCase) Update(ctx context.Context, slug string, anns []entity.GOAnnotation) error {
	if len(anns) == 0 {
		return apperr.Validation("the list of annotations must not be empty")
	}
	for i, a := range anns {
		if a.ID == "" {
			return apperr.Validation("[%d].id must not be null", i)
		}
		if a.Status != "" && !a.Status.Valid() {
			return apperr.Validation("[%d].status is invalid: %s", i, a.Status)
		}
		if a.Term != nil {
			var p []string
			blank(&p, "term.id", a.Term.ID)
			blank(&p, "term.name", a.Term.Name)
			blank(&p, "term.aspect", a.Term.Aspect)
			if len(p) > 0 {
				return apperr.Validation("[%d].%s", i, strings.Join(p, "; "))
			}
		}
	}
	return uc.repo.Update(ctx, slug, uc.targetSpecies, anns)
}

const gafHeader = "!gaf-version: 2.1\n" +
	"!generated-by: iBeetle-Base\n"

const gafColumns = "!DB\tDB_Object_ID\tDB_Object_Symbol\tQualifier\tGO_ID\tDB:Reference\tEvidence\tWith_or_From\tAspect\tDB_Object_Name\tDB_Object_Synonym\tDB_Object_Type\tTaxon\tDate\tAssigned_By\tAnnotation_Extension\tGene_Product_Form_ID\n"

// ForOfficialSubmission renders the INTERNAL annotations of the target species
// as a GAF file.
func (uc *UseCase) ForOfficialSubmission(ctx context.Context, slug string) (string, error) {
	anns, err := uc.repo.FindByStatus(ctx, slug, uc.targetSpecies, entity.GOInternal)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(gafHeader)
	b.WriteString("!date-generated: " + uc.now().Format("2006-01-02") + "\n")
	b.WriteString(gafColumns)
	for _, a := range anns {
		b.WriteString(a.ToGAF().Line())
		b.WriteString("\n")
	}
	return b.String(), nil
}
