// Package api is the HTTP presentation of the shorten slice: the Gin
// controller of the create endpoint, with no business logic.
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
// public origin of generated short URLs (a presentation setting, not a
// business outcome); trailing slashes are trimmed.
func NewHandler(uc *shorten.UseCase, baseURL string) *Handler {
	return &Handler{uc: uc, baseURL: strings.TrimRight(baseURL, "/")}
}

// Create handles POST /shorten: 201 with {"code", "short_url"} on
// success; 422 problem details for invalid input; 400 for a malformed
// JSON body (detected here, kind and document still central); 5xx for
// exhausted retries or infrastructure failures.
//
// It renders no error responses: every failure is attached via c.Error()
// and the error middleware is the single place that renders and logs
// problems.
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

	c.JSON(http.StatusCreated, dto.CreateResponse{
		Code:     su.Code(),
		ShortURL: h.baseURL + "/" + su.Code(),
	})
}
