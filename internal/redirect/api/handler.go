// Package api is the HTTP presentation of the redirect slice.
package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/redirect"
)

// Handler is the HTTP adapter of the redirect slice.
type Handler struct {
	uc *redirect.UseCase
}

// NewHandler constructs the handler over its use case.
func NewHandler(uc *redirect.UseCase) *Handler {
	return &Handler{uc: uc}
}

// Redirect responds to GET /:code with a 301 to the stored target, attaching failures to the error middleware instead of rendering them.
func (h *Handler) Redirect(c *gin.Context) {
	r, err := h.uc.Resolve(c.Request.Context(), c.Param("code"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.Redirect(http.StatusMovedPermanently, r.LongURL())
}
