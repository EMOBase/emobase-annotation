package handler

import (
	"io"
	"net/http"
	"strconv"

	"github.com/EMOBase/emobase-annotation/internal/pkg/api/middleware"
	"github.com/EMOBase/emobase-annotation/internal/pkg/auth"
	ucimage "github.com/EMOBase/emobase-annotation/internal/pkg/usecase/image"
	"github.com/gin-gonic/gin"
)

type ImageHandler struct {
	uc             *ucimage.UseCase
	maxUploadBytes int64
}

func NewImageHandler(uc *ucimage.UseCase, maxUploadBytes int64) *ImageHandler {
	return &ImageHandler{uc: uc, maxUploadBytes: maxUploadBytes}
}

// Get serves GET /images/:id?h=. Anonymous callers only see approved images.
func (h *ImageHandler) Get(c *gin.Context) {
	height := 0
	if s := c.Query("h"); s != "" {
		v, err := strconv.Atoi(s)
		if err != nil {
			badRequest(c, "h must be an integer")
			return
		}
		height = v
	}
	data, err := h.uc.Render(c.Request.Context(), middleware.Slug(c), c.Param("id"), height,
		auth.IsAuthenticated(c.Request.Context()))
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "max-age=864000")
	c.Data(http.StatusOK, "image/jpeg", data)
}

// Upload serves POST /images: multipart form data with up to 10 images.
func (h *ImageHandler) Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, h.maxUploadBytes)
	form, err := c.MultipartForm()
	if err != nil {
		badRequest(c, "invalid multipart form: "+err.Error())
		return
	}
	defer func() { _ = form.RemoveAll() }()

	opened, closeAll, err := uploads(form.File["images"])
	if err != nil {
		panic(err)
	}
	defer closeAll()
	files := make([]io.ReadSeeker, len(opened))
	for i, f := range opened {
		files[i] = f
	}
	metadata, err := h.uc.Upload(c.Request.Context(), middleware.Slug(c), files)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, metadata)
}

// Metadata serves POST /image-metadata/get.
func (h *ImageHandler) Metadata(c *gin.Context) {
	var ids []string
	if err := c.ShouldBindJSON(&ids); err != nil {
		badRequest(c, "body must be a JSON array of image ids")
		return
	}
	metadata, err := h.uc.Metadata(c.Request.Context(), middleware.Slug(c), ids)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, metadata)
}

// Pending serves GET /image-metadata/pending.
func (h *ImageHandler) Pending(c *gin.Context) {
	from, ok := intQuery(c, "from", 0)
	size, ok2 := intQuery(c, "size", 10)
	if !ok || !ok2 {
		return
	}
	metadata, err := h.uc.Pending(c.Request.Context(), middleware.Slug(c), from, size)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, metadata)
}

// Approve serves POST /image-metadata/approve.
func (h *ImageHandler) Approve(c *gin.Context) {
	var ids []string
	if err := c.ShouldBindJSON(&ids); err != nil {
		badRequest(c, "body must be a JSON array of image ids")
		return
	}
	if err := h.uc.Approve(c.Request.Context(), middleware.Slug(c), ids); err != nil {
		fail(c, err)
		return
	}
	noContent(c)
}

// Reject serves POST /image-metadata/reject.
func (h *ImageHandler) Reject(c *gin.Context) {
	var ids []string
	if err := c.ShouldBindJSON(&ids); err != nil {
		badRequest(c, "body must be a JSON array of image ids")
		return
	}
	if err := h.uc.Reject(c.Request.Context(), middleware.Slug(c), ids); err != nil {
		fail(c, err)
		return
	}
	noContent(c)
}
