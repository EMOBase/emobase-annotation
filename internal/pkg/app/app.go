// Package app wires the repositories, use cases and handlers into the router.
package app

import (
	"context"
	"path/filepath"

	pkgapi "github.com/EMOBase/emobase-annotation/internal/pkg/api"
	"github.com/EMOBase/emobase-annotation/internal/pkg/api/handler"
	"github.com/EMOBase/emobase-annotation/internal/pkg/auth"
	configs "github.com/EMOBase/emobase-annotation/internal/pkg/config"
	"github.com/EMOBase/emobase-annotation/internal/pkg/esx"
	"github.com/EMOBase/emobase-annotation/internal/pkg/genomics"
	repogo "github.com/EMOBase/emobase-annotation/internal/pkg/repository/goannotation"
	repoimage "github.com/EMOBase/emobase-annotation/internal/pkg/repository/image"
	repolethality "github.com/EMOBase/emobase-annotation/internal/pkg/repository/lethality"
	repophenotype "github.com/EMOBase/emobase-annotation/internal/pkg/repository/phenotype"
	repopublication "github.com/EMOBase/emobase-annotation/internal/pkg/repository/publication"
	"github.com/EMOBase/emobase-annotation/internal/pkg/storage"
	ucgo "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/goannotation"
	ucimage "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/image"
	uclethality "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/lethality"
	ucphenotype "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/phenotype"
	ucpublication "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/publication"
	"github.com/gin-gonic/gin"
)

// NewRouter builds the API router from the configuration.
func NewRouter(ctx context.Context, cfg *configs.Config) (*gin.Engine, error) {
	es, err := esx.New(cfg.Elasticsearch.Addresses)
	if err != nil {
		return nil, err
	}
	images, err := storage.NewImages(cfg.Data.ImageDir, cfg.Data.CommunitySubdir)
	if err != nil {
		return nil, err
	}

	var validator *auth.Validator
	if cfg.Keycloak.URL != "" {
		validator, err = auth.NewValidator(ctx, cfg.Keycloak.URL, cfg.Keycloak.Realm,
			cfg.Keycloak.Issuer, cfg.Keycloak.RequiredRole, cfg.Keycloak.DevBypassAuth)
		if err != nil {
			return nil, err
		}
	}

	prefix := cfg.Elasticsearch.IndexPrefix
	synonyms := filepath.Join(cfg.Data.Dir, "phenotypeservice", "synonyms.txt")

	imageUC := ucimage.New(repoimage.New(es, prefix), images)
	phenotypeUC := ucphenotype.New(repophenotype.New(es, prefix, synonyms), imageUC)
	lethalityUC := uclethality.New(repolethality.New(es, prefix))
	goUC := ucgo.New(repogo.New(es, prefix), cfg.GO.TargetSpecies, cfg.GO.TargetTaxon)
	publicationUC := ucpublication.New(repopublication.New(es, prefix))

	return pkgapi.NewRouter(pkgapi.Deps{
		Genomics:    genomics.New(cfg.Genomics),
		Validator:   validator,
		Phenotypes:  handler.NewPhenotypeHandler(phenotypeUC, cfg.Data.MaxUploadBytes),
		Lethality:   handler.NewLethalityHandler(lethalityUC),
		GO:          handler.NewGOAnnotationHandler(goUC),
		Images:      handler.NewImageHandler(imageUC, cfg.Data.MaxUploadBytes),
		Publication: handler.NewPublicationHandler(publicationUC),
		Docs:        handler.NewDocsHandler(cfg.OpenAPI.ServerURL),
	}), nil
}
