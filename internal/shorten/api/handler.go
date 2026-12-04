// Package api is the HTTP presentation of the shorten slice: the Gin
// controller of the create endpoint. It is the only file of the slice
// that touches the framework: it translates requests into use case calls
// and use case results/errors into responses. It contains no business
// logic — attribute rules live in the value objects, orchestration in the
// use case.
package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	kinds "urlshortener/internal/errors"
	"urlshortener/internal/shorten"
	"urlshortener/internal/shorten/api/dto"
)

// Handler is the HTTP adapter (controller) of the shorten slice.
type Handler struct {
	uc      *shorten.UseCase
	baseURL string
}

// NewHandler constructs the handler over its use case. baseURL is the
// public origin of generated short URLs (e.g. "https://sho.rt"): a
// presentation setting — it shapes the response, not the business
// outcome — so it lives here in the HTTP adapter. Trailing slashes are
// trimmed so "https://sho.rt/" and "https://sho.rt" render identical
// short URLs.
func NewHandler(uc *shorten.UseCase, baseURL string) *Handler {
	return &Handler{uc: uc, baseURL: strings.TrimRight(baseURL, "/")}
}

// Create handles POST /shorten:
//
//   - 201 with {"code", "short_url"} on success;
//   - 422 problem details for invalid input (Validation kind from the
//     domain) — rejected input persists nothing;
//   - 400 problem details for a malformed JSON body (a transport-shaped
//     failure whose DETECTION stays here; the taxonomy kind and the
//     final document are central);
//   - 5xx problem details for exhausted retries or infrastructure
//     failures — internal error text never reaches the user.
//
// The handler renders NO error responses. Every failure — including
// malformed JSON — is attached via c.Error() and the error middleware
// (internal/api) is the single place that renders the problem and logs
// the failure. The success response below is the only body a handler
// writes.
func (h *Handler) Create(c *gin.Context) {
	var req dto.CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(kinds.Declare(kinds.Validation,
			"the request body must be valid JSON with a \"url\" field"))
		return
	}

	su, err := h.uc.Create(c.Request.Context(), req.URL)
	if err != nil {
		_ = c.Error(err)
		return
	}

	// The RESPONSE is the presentation's business — the entity from the
	// use case is rendered here, public short URL included.
	c.JSON(http.StatusCreated, dto.CreateResponse{
		Code:     su.Code(),
		ShortURL: h.baseURL + "/" + su.Code(),
	})
}
