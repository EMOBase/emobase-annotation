package middleware

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/EMOBase/emobase-annotation/internal/pkg/apires"
	"github.com/EMOBase/emobase-annotation/internal/pkg/auth"
	"github.com/EMOBase/emobase-annotation/internal/pkg/genomics"
	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

const (
	slugKey = "versionSlug"
	nameKey = "versionName"
)

func NewCORS() gin.HandlerFunc {
	c := cors.DefaultConfig()
	c.AllowAllOrigins = true
	c.AddAllowMethods(http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions)
	c.AddAllowHeaders("Authorization", "Content-Type", "X-Request-ID")
	return cors.New(c)
}

// Logger logs one line per request, without bodies: uploads are large.
func Logger(skipPaths ...string) gin.HandlerFunc {
	skip := map[string]bool{}
	for _, p := range skipPaths {
		skip[p] = true
	}
	return func(c *gin.Context) {
		start := time.Now()
		logger := log.With().Str("req.id", requestid.Get(c)).Logger()
		c.Request = c.Request.WithContext(logger.WithContext(c.Request.Context()))
		c.Next()
		if skip[c.Request.URL.Path] {
			return
		}
		logger.Info().
			Str("method", c.Request.Method).
			Str("path", c.Request.URL.Path).
			Int("status", c.Writer.Status()).
			Dur("latency", time.Since(start)).
			Msg("request")
	}
}

// Version resolves the optional ?version= query parameter, which names a
// genomics data version, into the version's index slug. No parameter means the
// genomics default version.
func Version(client *genomics.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		v, err := client.Resolve(c.Request.Context(), c.Query("version"))
		switch {
		case err == nil:
			c.Set(slugKey, v.Slug)
			c.Set(nameKey, v.Name)
			c.Next()
		case errors.Is(err, genomics.ErrUnknownVersion):
			apires.AbortFail(c, http.StatusBadRequest, err.Error())
		default:
			log.Ctx(c.Request.Context()).Error().Err(err).Msg("cannot resolve data version")
			apires.AbortFail(c, http.StatusServiceUnavailable, "cannot determine the data version: "+err.Error())
		}
	}
}

// Slug returns the version slug set by the Version middleware.
func Slug(c *gin.Context) string { return c.GetString(slugKey) }

func bearer(c *gin.Context) (string, bool) {
	h := c.GetHeader("Authorization")
	return h, strings.HasPrefix(h, "Bearer ")
}

// OptionalAuth validates a bearer token if the request has one (an invalid
// token is a 401) and lets anonymous requests through.
func OptionalAuth(v *auth.Validator) gin.HandlerFunc {
	return func(c *gin.Context) {
		h, ok := bearer(c)
		if !ok {
			c.Next()
			return
		}
		authenticate(c, v, h)
	}
}

// RequireAuth only lets requests with a valid bearer token through.
func RequireAuth(v *auth.Validator) gin.HandlerFunc {
	return func(c *gin.Context) {
		h, ok := bearer(c)
		if !ok {
			apires.AbortFail(c, http.StatusUnauthorized, "authentication required")
			return
		}
		authenticate(c, v, h)
	}
}

func authenticate(c *gin.Context, v *auth.Validator, header string) {
	if v == nil {
		apires.AbortFail(c, http.StatusUnauthorized, "authentication is not configured")
		return
	}
	user, err := v.Validate(c.Request.Context(), header)
	if err != nil {
		log.Ctx(c.Request.Context()).Warn().Err(err).Msg("access token validation failed")
		apires.AbortFail(c, http.StatusUnauthorized, "invalid token")
		return
	}
	c.Request = c.Request.WithContext(auth.WithUsername(c.Request.Context(), user))
	c.Next()
}
