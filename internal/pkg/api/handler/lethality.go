package handler

import (
	"net/http"

	"github.com/EMOBase/emobase-annotation/internal/pkg/api/middleware"
	uclethality "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/lethality"
	"github.com/gin-gonic/gin"
)

type LethalityHandler struct{ uc *uclethality.UseCase }

func NewLethalityHandler(uc *uclethality.UseCase) *LethalityHandler { return &LethalityHandler{uc: uc} }

// Get serves GET /lethality/:ibNumber.
func (h *LethalityHandler) Get(c *gin.Context) {
	l, err := h.uc.Get(c.Request.Context(), middleware.Slug(c), c.Param("ibNumber"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, l)
}
