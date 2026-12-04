// Package api is the HTTP presentation of the redirect slice: the Gin
// controller of the resolve endpoint.
package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/redirect"
)

// Handler is the HTTP adapter (controller) of the redirect slice.
type Handler struct {
	uc *redirect.UseCase
}

// NewHandler constructs the handler over its use case.
func NewHandler(uc *redirect.UseCase) *Handler {
	return &Handler{uc: uc}
}

// Redirect handles GET /:code: 301 with Location set to the stored
// target on success; 404 problem details for an unknown code; 5xx for
// infrastructure failures. It renders no error responses — failures are
// attached via c.Error() and the error middleware is the one place that
// renders and logs problems.
//
// 301 (not 302) is a permanent redirect, correct because codes are
// immutable; a mutable-code future would have to revisit it. gin's
// c.Redirect delegates to net/http.Redirect, which hex-escapes only
// non-ASCII bytes, so a pure-ASCII target appears in Location exactly
// as stored.
func (h *Handler) Redirect(c *gin.Context) {
	r, err := h.uc.Resolve(c.Request.Context(), c.Param("code"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.Redirect(http.StatusMovedPermanently, r.LongURL())
}
