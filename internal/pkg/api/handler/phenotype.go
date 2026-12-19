package handler

import (
	"io"
	"net/http"
	"strconv"

	"github.com/EMOBase/emobase-annotation/internal/pkg/api/middleware"
	"github.com/EMOBase/emobase-annotation/internal/pkg/entity"
	ucphenotype "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/phenotype"
	"github.com/gin-gonic/gin"
)

type PhenotypeHandler struct {
	uc             *ucphenotype.UseCase
	maxUploadBytes int64
}

func NewPhenotypeHandler(uc *ucphenotype.UseCase, maxUploadBytes int64) *PhenotypeHandler {
	return &PhenotypeHandler{uc: uc, maxUploadBytes: maxUploadBytes}
}

// Create serves POST /phenotypes: multipart form data with the phenotype as a
// JSON part and any number of images.
func (h *PhenotypeHandler) Create(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxUploadBytes)
	form, err := c.MultipartForm()
	if err != nil {
		badRequest(c, "invalid multipart form: "+err.Error())
		return
	}
	defer func() { _ = form.RemoveAll() }()

	values := form.Value["phenotype"]
	if len(values) != 1 {
		badRequest(c, "exactly one phenotype part is required")
		return
	}
	var p entity.Phenotype
	if err := jsonUnmarshal([]byte(values[0]), &p); err != nil {
		badRequest(c, "phenotype is not valid JSON: "+err.Error())
		return
	}

	opened, closeAll, err := uploads(form.File["images"])
	if err != nil {
		panic(err)
	}
	defer closeAll()
	files := make([]io.ReadSeeker, len(opened))
	for i, f := range opened {
		files[i] = f
	}

	created, err := h.uc.Create(c.Request.Context(), middleware.Slug(c), p, files)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, created)
}

// ByGene serves GET /phenotypes/by-gene/:gene.
func (h *PhenotypeHandler) ByGene(c *gin.Context) {
	ps, err := h.uc.FindByGene(c.Request.Context(), middleware.Slug(c), c.Param("gene"))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, ps)
}

// Delete serves DELETE /phenotypes/:id.
func (h *PhenotypeHandler) Delete(c *gin.Context) {
	if err := h.uc.Delete(c.Request.Context(), middleware.Slug(c), c.Param("id")); err != nil {
		fail(c, err)
		return
	}
	noContent(c)
}

// Search serves GET /phenotype-groups/search.
func (h *PhenotypeHandler) Search(c *gin.Context) {
	penetrance, ok := floatQuery(c, "penetrance", 0.5)
	from, ok2 := intQuery(c, "from", 0)
	size, ok3 := intQuery(c, "size", 20)
	if !ok || !ok2 || !ok3 {
		return
	}
	res, err := h.uc.Search(c.Request.Context(), middleware.Slug(c), c.Query("query"), float32(penetrance), from, size)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func intQuery(c *gin.Context, name string, def int) (int, bool) {
	s := c.Query(name)
	if s == "" {
		return def, true
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		badRequest(c, name+" must be an integer")
		return 0, false
	}
	return v, true
}

func floatQuery(c *gin.Context, name string, def float64) (float64, bool) {
	s := c.Query(name)
	if s == "" {
		return def, true
	}
	v, err := strconv.ParseFloat(s, 32)
	if err != nil {
		badRequest(c, name+" must be a number")
		return 0, false
	}
	return v, true
}
