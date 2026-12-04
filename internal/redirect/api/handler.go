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

// Redirect handles GET /:code:
//
//   - 301 with Location set to the stored target on success;
//   - 404 problem details for an unknown code (NotFound kind);
//   - 5xx problem details for infrastructure failures — internal error
//     text never reaches the user.
//
// The handler renders NO error responses. Failures are attached via
// c.Error() and the error middleware (internal/api) is the single place
// that renders the problem and logs the failure. The 301 below is the
// only response a handler writes.
//
// 301 vs 302, documented: v1 mandates a permanent redirect. 301 lets
// browsers and proxies cache the mapping, which is correct because codes
// are immutable — there is no API to re-point a code. If codes ever
// become mutable, this must be revisited (a cached 301 hides re-pointings
// from clients that saw it).
//
// Location exactness: gin's c.Redirect delegates to net/http.Redirect,
// which hex-escapes only non-ASCII bytes of the target. The stored target
// was already validated by shorten's value objects (absolute http/https
// with a host); a pure-ASCII target appears in the Location header
// exactly as stored.
func (h *Handler) Redirect(c *gin.Context) {
	r, err := h.uc.Resolve(c.Request.Context(), c.Param("code"))
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.Redirect(http.StatusMovedPermanently, r.LongURL())
}
