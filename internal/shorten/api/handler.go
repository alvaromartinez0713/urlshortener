// Package api is the HTTP presentation of the shorten slice.
package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	kinds "urlshortener/internal/errors"
	"urlshortener/internal/shorten"
	"urlshortener/internal/shorten/api/dto"
)

// Handler is the HTTP adapter of the shorten slice.
type Handler struct {
	uc      shorten.Creator
	baseURL string
}

// NewHandler constructs the handler over its use case and the public base URL, trimmed of trailing slashes.
func NewHandler(uc shorten.Creator, baseURL string) *Handler {
	return &Handler{uc: uc, baseURL: strings.TrimRight(baseURL, "/")}
}

// Create handles POST /shorten, attaching every failure to the error middleware instead of rendering it.
func (h *Handler) Create(c *gin.Context) {
	var req dto.CreateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		_ = c.Error(kinds.Declare(kinds.Validation,
			"the request body must be valid JSON with a \"url\" field"))
		return
	}

	su, err := h.uc.Create(c.Request.Context(), req.URL, shorten.CreateOptions{ExpiresAt: req.ExpiresAt})
	if err != nil {
		_ = c.Error(err)
		return
	}

	status := http.StatusCreated
	if !su.Created {
		status = http.StatusOK
	}
	c.JSON(status, dto.CreateResponse{
		Code:      su.Code(),
		ShortURL:  h.baseURL + "/" + su.Code(),
		ExpiresAt: su.ExpiresAt(),
	})
}
