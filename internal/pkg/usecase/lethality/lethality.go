package lethality

import (
	"context"

	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
)

type Repository interface {
	FindByIB(ctx context.Context, slug, ib string) (*entity.Lethality, error)
}

type UseCase struct{ repo Repository }

func New(repo Repository) *UseCase { return &UseCase{repo: repo} }

// Get returns the death percentages of an iB number, all -1 if unknown.
func (uc *UseCase) Get(ctx context.Context, slug, ib string) (entity.Lethality, error) {
	l, err := uc.repo.FindByIB(ctx, slug, ib)
	if err != nil {
		return entity.Lethality{}, err
	}
	if l == nil {
		return entity.UnknownLethality(), nil
	}
	return *l, nil
}
