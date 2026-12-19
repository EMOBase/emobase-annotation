package handler

import (
	"net/http"

	"github.com/EMOBase/emobase-annotation/internal/pkg/api/middleware"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	ucpublication "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/publication"
	"github.com/gin-gonic/gin"
)

type PublicationHandler struct{ uc *ucpublication.UseCase }

func NewPublicationHandler(uc *ucpublication.UseCase) *PublicationHandler {
	return &PublicationHandler{uc: uc}
}

// Get serves GET /publications/:id.
func (h *PublicationHandler) Get(c *gin.Context) {
	p, err := h.uc.Get(c.Request.Context(), middleware.Slug(c), c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, p)
}

// ByGene serves GET /publications/by-gene/:gene.
func (h *PublicationHandler) ByGene(c *gin.Context) {
	ps, err := h.uc.ByGene(c.Request.Context(), middleware.Slug(c), c.Param("gene"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, ps)
}

// Create serves POST /publications.
func (h *PublicationHandler) Create(c *gin.Context) {
	var p entity.Publication
	if err := c.ShouldBindJSON(&p); err != nil {
		badRequest(c, "invalid JSON: "+err.Error())
		return
	}
	created, err := h.uc.Create(c.Request.Context(), middleware.Slug(c), p)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, created)
}

// Delete serves DELETE /publications/:id.
func (h *PublicationHandler) Delete(c *gin.Context) {
	if err := h.uc.Delete(c.Request.Context(), middleware.Slug(c), c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	noContent(c)
}
