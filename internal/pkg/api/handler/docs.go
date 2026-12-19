package handler

import (
	"net/http"
	"strings"

	"github.com/EMOBase/emobase-annotation/docs"
	"github.com/gin-gonic/gin"
)

type DocsHandler struct{ spec []byte }

// NewDocsHandler serves the OpenAPI document. serverURL, if set, becomes the
// document's server; otherwise the spec's relative URL is kept.
func NewDocsHandler(serverURL string) *DocsHandler {
	spec := docs.OpenAPI
	if serverURL != "" {
		spec = []byte(strings.Replace(string(spec), "- url: /", "- url: "+serverURL, 1))
	}
	return &DocsHandler{spec: spec}
}

func (h *DocsHandler) Spec(c *gin.Context) {
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", h.spec)
}

const swaggerPage = `<!doctype html><html><head><meta charset="utf-8"><title>EMOBase Annotation API</title>
<link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css"></head>
<body><div id="ui"></div>
<script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
<script>SwaggerUIBundle({url: "docs/openapi.yaml", dom_id: "#ui"});</script></body></html>`

func (h *DocsHandler) UI(c *gin.Context) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(swaggerPage))
}
