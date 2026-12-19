package api

import (
	"net/http"

	"github.com/EMOBase/emobase-annotation/internal/pkg/api/handler"
	"github.com/EMOBase/emobase-annotation/internal/pkg/api/middleware"
	"github.com/EMOBase/emobase-annotation/internal/pkg/auth"
	"github.com/EMOBase/emobase-annotation/internal/pkg/genomics"
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
)

type Deps struct {
	Genomics    *genomics.Client
	Validator   *auth.Validator // nil: protected routes answer 401
	Phenotypes  *handler.PhenotypeHandler
	Lethality   *handler.LethalityHandler
	GO          *handler.GOAnnotationHandler
	Images      *handler.ImageHandler
	Publication *handler.PublicationHandler
	Docs        *handler.DocsHandler
}

func NewRouter(d Deps) *gin.Engine {
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.Use(
		requestid.New(),
		gin.CustomRecovery(Recovery),
		middleware.Logger("/health", "/docs", "/docs/openapi.yaml"),
		middleware.NewCORS(),
	)

	router.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "OK"}) })
	router.GET("/docs", d.Docs.UI)
	router.GET("/docs/openapi.yaml", d.Docs.Spec)

	// Every other route works on one data version, chosen by ?version= and
	// defaulting to the genomics service's default version.
	v := router.Group("", middleware.Version(d.Genomics))
	optional := middleware.OptionalAuth(d.Validator)
	required := middleware.RequireAuth(d.Validator)

	v.POST("/phenotypes", d.Phenotypes.Create)
	v.GET("/phenotypes/by-gene/:gene", d.Phenotypes.ByGene)
	v.DELETE("/phenotypes/:id", required, d.Phenotypes.Delete)
	v.GET("/phenotype-groups/search", d.Phenotypes.Search)
	v.GET("/lethality/:ibNumber", d.Lethality.Get)

	v.POST("/go-annotations/unreviewed", d.GO.CreateUnreviewed)
	v.GET("/go-annotations/by-genes/:genes", d.GO.ByGenes)
	v.GET("/go-annotations/for-internal-review", d.GO.ForInternalReview)
	v.GET("/go-annotations/for-official-submission", d.GO.ForOfficialSubmission)
	v.PUT("/go-annotations", required, d.GO.Update)
	v.PUT("/go-annotations/", required, d.GO.Update)

	v.GET("/images/:id", optional, d.Images.Get)
	v.POST("/images", d.Images.Upload)
	v.POST("/image-metadata/get", d.Images.Metadata)
	v.GET("/image-metadata/pending", d.Images.Pending)
	v.POST("/image-metadata/approve", required, d.Images.Approve)
	v.POST("/image-metadata/reject", required, d.Images.Reject)

	v.GET("/publications/by-gene/:gene", d.Publication.ByGene)
	v.GET("/publications/:id", d.Publication.Get)
	v.POST("/publications", d.Publication.Create)
	v.DELETE("/publications/:id", required, d.Publication.Delete)

	return router
}
