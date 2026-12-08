// Package presenter renders application errors as RFC 9457 problem documents.
package presenter

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api/requestctx"
	kinds "urlshortener/internal/errors"
)

// ProblemTypeBase is the base URI every problem type URI is built on.
const ProblemTypeBase = "https://alvaromartinez0713.github.io/urlshortener/problems/"

// TypeURI returns the full RFC 9457 type URI for a problem slug.
func TypeURI(slug string) string {
	return ProblemTypeBase + slug
}

// Problem is one RFC 9457 problem document ready to render.
type Problem struct {
	// Status is the HTTP status code of the problem.
	Status int
	// Type is the full problem type URI (see TypeURI).
	Type string
	// Detail is the human-readable explanation of this occurrence.
	Detail string
	// Instance identifies this occurrence; when empty, WriteProblem fills it with the request path and an occurrence id.
	Instance string
	// Extensions render as additional top-level members.
	Extensions map[string]any
}

var recommendedTitles = map[int]string{
	http.StatusUnprocessableEntity: "Unprocessable Content",
}

// Title derives the problem title from the status code.
func (p Problem) Title() string {
	if t, ok := recommendedTitles[p.Status]; ok {
		return t
	}
	return http.StatusText(p.Status)
}

func instanceID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}

// GenericInternalProblem returns the canonical generic 500 problem.
func GenericInternalProblem() Problem {
	return Problem{
		Status: http.StatusInternalServerError,
		Type:   TypeURI("internal-error"),
		Detail: "the request could not be processed at this time",
	}
}

// WriteProblem renders p as a complete RFC 9457 problem response and aborts the chain.
func WriteProblem(c *gin.Context, p Problem) {
	instance := p.Instance
	if instance == "" && c.Request != nil {
		id, ok := requestctx.FromContext(c.Request.Context())
		if !ok {
			id = instanceID()
		}
		instance = c.Request.URL.Path + "#" + id
	}

	c.Header("Content-Type", "application/problem+json")
	body := gin.H{
		"type":     p.Type,
		"title":    p.Title(),
		"status":   p.Status,
		"detail":   p.Detail,
		"instance": instance,
	}
	for k, v := range p.Extensions {
		body[k] = v
	}
	c.AbortWithStatusJSON(p.Status, body)
}

// ProblemFor maps a transport-neutral kind to its canonical RFC 9457 problem document.
func ProblemFor(kind kinds.Kind, classified error) Problem {
	if kind == kinds.Internal || classified == nil {
		return GenericInternalProblem()
	}
	detail := classified.Error()
	switch kind {
	case kinds.Validation:
		return Problem{
			Status: http.StatusUnprocessableEntity,
			Type:   TypeURI("invalid-input"),
			Detail: detail,
		}
	case kinds.NotFound:
		return Problem{
			Status: http.StatusNotFound,
			Type:   TypeURI("not-found"),
			Detail: detail,
		}
	case kinds.Gone:
		return Problem{
			Status: http.StatusGone,
			Type:   TypeURI("link-expired"),
			Detail: detail,
		}
	case kinds.Unauthorized:
		return Problem{
			Status: http.StatusUnauthorized,
			Type:   TypeURI("unauthorized"),
			Detail: detail,
		}
	case kinds.RateLimited:
		return Problem{
			Status: http.StatusTooManyRequests,
			Type:   TypeURI("rate-limited"),
			Detail: detail,
		}
	default:
		return GenericInternalProblem()
	}
}
