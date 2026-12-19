package image

import (
	"context"
	"io"

	"github.com/EMOBase/emobase-annotation/internal/pkg/apperr"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	"github.com/EMOBase/emobase-annotation/internal/pkg/imageproc"
	"github.com/google/uuid"
)

const (
	MaxUploadFiles = 10
	MaxIDs         = 10000
)

type Repository interface {
	FindByIDs(ctx context.Context, slug string, ids []string) ([]entity.ImageDoc, error)
	FindPending(ctx context.Context, slug string, from, size int) ([]entity.ImageDoc, error)
	CreateCommunity(ctx context.Context, slug string, docs []entity.ImageDoc) error
	Approve(ctx context.Context, slug string, ids []string) error
	FindCommunityByIDs(ctx context.Context, slug string, ids []string) ([]entity.ImageDoc, error)
	DeleteCommunity(ctx context.Context, slug string, ids []string) error
}

type Storage interface {
	Save(id string, src io.Reader) (string, error)
	Open(rel string) (io.ReadCloser, error)
	Delete(rel string) error
}

type UseCase struct {
	repo    Repository
	storage Storage
}

func New(repo Repository, storage Storage) *UseCase {
	return &UseCase{repo: repo, storage: storage}
}

// Render returns the image as JPEG. An anonymous caller only gets approved
// images. height 0 means the original size.
func (uc *UseCase) Render(ctx context.Context, slug, id string, height int, authenticated bool) ([]byte, error) {
	docs, err := uc.repo.FindByIDs(ctx, slug, []string{id})
	if err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return nil, apperr.NotFound("image not found")
	}
	doc := docs[0]
	if height != 0 && !imageproc.AllowedHeights[height] {
		return nil, apperr.Validation("h must be one of 25, 50, 75, 100, 150, 200, 250, 300")
	}
	if !authenticated && doc.Status != entity.ImageApproved {
		return nil, apperr.Forbidden("image is not approved")
	}
	f, err := uc.storage.Open(doc.Filepath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return imageproc.Render(f, height, doc.Watermark)
}

// Upload stores community images as pending and returns their metadata.
func (uc *UseCase) Upload(ctx context.Context, slug string, files []io.ReadSeeker) ([]entity.ImageMetadata, error) {
	if len(files) == 0 || len(files) > MaxUploadFiles {
		return nil, apperr.Validation("images must contain between 1 and %d files", MaxUploadFiles)
	}
	for i, f := range files {
		if err := imageproc.Validate(f); err != nil {
			return nil, apperr.Validation("images[%d] is not a supported image (jpeg, png or gif)", i)
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}

	docs := make([]entity.ImageDoc, 0, len(files))
	cleanup := func() {
		for _, d := range docs {
			_ = uc.storage.Delete(d.Filepath)
		}
	}
	for _, f := range files {
		id := uuid.NewString()
		path, err := uc.storage.Save(id, f)
		if err != nil {
			cleanup()
			return nil, err
		}
		docs = append(docs, entity.ImageDoc{ID: id, Filepath: path})
	}
	if err := uc.repo.CreateCommunity(ctx, slug, docs); err != nil {
		cleanup()
		return nil, err
	}
	out := make([]entity.ImageMetadata, len(docs))
	for i, d := range docs {
		out[i] = entity.ImageMetadata{ID: d.ID, Status: entity.ImagePending}
	}
	return out, nil
}

func validateIDs(ids []string) error {
	if len(ids) == 0 || len(ids) > MaxIDs {
		return apperr.Validation("ids must contain between 1 and %d items", MaxIDs)
	}
	for _, id := range ids {
		if id == "" {
			return apperr.Validation("ids must not contain blank items")
		}
	}
	return nil
}

func (uc *UseCase) Metadata(ctx context.Context, slug string, ids []string) ([]entity.ImageMetadata, error) {
	if err := validateIDs(ids); err != nil {
		return nil, err
	}
	return uc.lookup(ctx, slug, ids)
}

// Lookup is Metadata without the request limits, for other use cases.
func (uc *UseCase) Lookup(ctx context.Context, slug string, ids []string) ([]entity.ImageMetadata, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return uc.lookup(ctx, slug, ids)
}

func (uc *UseCase) lookup(ctx context.Context, slug string, ids []string) ([]entity.ImageMetadata, error) {
	docs, err := uc.repo.FindByIDs(ctx, slug, ids)
	if err != nil {
		return nil, err
	}
	out := make([]entity.ImageMetadata, len(docs))
	for i, d := range docs {
		out[i] = d.Public()
	}
	return out, nil
}

func (uc *UseCase) Pending(ctx context.Context, slug string, from, size int) ([]entity.ImageMetadata, error) {
	if from < 0 || size < 0 {
		return nil, apperr.Validation("from and size must not be negative")
	}
	docs, err := uc.repo.FindPending(ctx, slug, from, size)
	if err != nil {
		return nil, err
	}
	out := make([]entity.ImageMetadata, len(docs))
	for i, d := range docs {
		out[i] = d.Public()
	}
	return out, nil
}

func (uc *UseCase) Approve(ctx context.Context, slug string, ids []string) error {
	if err := validateIDs(ids); err != nil {
		return err
	}
	return uc.repo.Approve(ctx, slug, ids)
}

// Reject deletes community images (files first) and their metadata. iBeetle
// images are never deleted.
func (uc *UseCase) Reject(ctx context.Context, slug string, ids []string) error {
	if err := validateIDs(ids); err != nil {
		return err
	}
	return uc.Discard(ctx, slug, ids)
}

// Discard is Reject without the request limits, for other use cases.
func (uc *UseCase) Discard(ctx context.Context, slug string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	docs, err := uc.repo.FindCommunityByIDs(ctx, slug, ids)
	if err != nil {
		return err
	}
	for _, d := range docs {
		if err := uc.storage.Delete(d.Filepath); err != nil {
			return err
		}
	}
	return uc.repo.DeleteCommunity(ctx, slug, ids)
}
