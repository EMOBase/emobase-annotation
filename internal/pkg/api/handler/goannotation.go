package handler

import (
	"net/http"

	"github.com/EMOBase/emobase-annotation/internal/pkg/api/middleware"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	ucgo "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/goannotation"
	"github.com/gin-gonic/gin"
)

type GOAnnotationHandler struct{ uc *ucgo.UseCase }

func NewGOAnnotationHandler(uc *ucgo.UseCase) *GOAnnotationHandler {
	return &GOAnnotationHandler{uc: uc}
}

// CreateUnreviewed serves POST /go-annotations/unreviewed.
func (h *GOAnnotationHandler) CreateUnreviewed(c *gin.Context) {
	var a entity.GOAnnotation
	if err := c.ShouldBindJSON(&a); err != nil {
		badRequest(c, "invalid JSON: "+err.Error())
		return
	}
	created, err := h.uc.CreateUnreviewed(c.Request.Context(), middleware.Slug(c), a)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, created)
}

// ByGenes serves GET /go-annotations/by-genes/:genes.
func (h *GOAnnotationHandler) ByGenes(c *gin.Context) {
	anns, err := h.uc.ByGenes(c.Request.Context(), middleware.Slug(c), c.Param("genes"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, anns)
}

// ForInternalReview serves GET /go-annotations/for-internal-review.
func (h *GOAnnotationHandler) ForInternalReview(c *gin.Context) {
	anns, err := h.uc.ForInternalReview(c.Request.Context(), middleware.Slug(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, anns)
}

// Update serves PUT /go-annotations.
func (h *GOAnnotationHandler) Update(c *gin.Context) {
	var anns []entity.GOAnnotation
	if err := c.ShouldBindJSON(&anns); err != nil {
		badRequest(c, "invalid JSON: "+err.Error())
		return
	}
	if err := h.uc.Update(c.Request.Context(), middleware.Slug(c), anns); err != nil {
		fail(c, err)
		return
	}
	noContent(c)
}

// ForOfficialSubmission serves GET /go-annotations/for-official-submission.
func (h *GOAnnotationHandler) ForOfficialSubmission(c *gin.Context) {
	gaf, err := h.uc.ForOfficialSubmission(c.Request.Context(), middleware.Slug(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(gaf))
}
