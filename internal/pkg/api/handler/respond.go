package handler

import (
	"errors"
	"mime/multipart"
	"net/http"

	"github.com/EMOBase/emobase-annotation/internal/pkg/apires"
	"github.com/EMOBase/emobase-annotation/internal/pkg/apperr"
	"github.com/EMOBase/emobase-annotation/internal/pkg/genomics"
	"github.com/gin-gonic/gin"
)

// fail answers with the status that fits err. Anything unexpected panics, and
// the recovery middleware answers 500.
func fail(c *gin.Context, err error) {
	switch apperr.KindOf(err) {
	case apperr.KindValidation:
		apires.Fail(c, http.StatusBadRequest, err.Error())
		return
	case apperr.KindNotFound:
		apires.Fail(c, http.StatusNotFound, err.Error())
		return
	case apperr.KindForbidden:
		apires.Fail(c, http.StatusForbidden, err.Error())
		return
	}
	if errors.Is(err, genomics.ErrUnknownVersion) {
		apires.Fail(c, http.StatusBadRequest, err.Error())
		return
	}
	panic(err)
}

func badRequest(c *gin.Context, msg string) { apires.Fail(c, http.StatusBadRequest, msg) }

func noContent(c *gin.Context) { c.Status(http.StatusNoContent) }

// uploads opens the files of a multipart form field. The caller must call the
// returned close function.
func uploads(headers []*multipart.FileHeader) (files []multipart.File, closeAll func(), err error) {
	closeAll = func() {
		for _, f := range files {
			_ = f.Close()
		}
	}
	for _, h := range headers {
		f, err := h.Open()
		if err != nil {
			closeAll()
			return nil, func() {}, err
		}
		files = append(files, f)
	}
	return files, closeAll, nil
}
