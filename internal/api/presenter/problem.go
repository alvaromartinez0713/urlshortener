// Package presenter renders application errors as RFC 9457 problem
// documents for the whole API, using only the transport-neutral taxonomy.
package presenter

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api/middleware/requestid"
	kinds "urlshortener/internal/errors"
)

// ProblemTypeBase is the base URI for every problem "type" this API
// emits (RFC 9457); each problem appends one stable slug via TypeURI.
const ProblemTypeBase = "https://alvaromartinez0713.github.io/urlshortener/problems/"

// TypeURI returns the full RFC 9457 type URI for a problem slug.
func TypeURI(slug string) string {
	return ProblemTypeBase + slug
}

// Problem is one RFC 9457 problem document ready to render.
type Problem struct {
	// Status is the HTTP status code; it also fills the "status"
	// and "title" members.
	Status int
	// Type is the full problem type URI (see TypeURI).
	Type string
	// Detail is the human-readable explanation of this occurrence.
	Detail string
	// Instance (RFC 9457 §3.1.5) identifies this occurrence. When empty,
	// WriteProblem fills it per request with the request path plus an
	// occurrence id ("/path#<id>"); an explicit value is rendered verbatim.
	Instance string
	// Extensions (RFC 9457 §3.2) render as additional top-level members.
	Extensions map[string]any
}

// recommendedTitles overrides http.StatusText with RFC 9110 phrases;
// notably 422 is "Unprocessable Content".
var recommendedTitles = map[int]string{
	http.StatusUnprocessableEntity: "Unprocessable Content",
}

// Title derives the "title" from the status code; RFC 9110 phrases win
// over Legacy stdlib ones.
func (p Problem) Title() string {
	if t, ok := recommendedTitles[p.Status]; ok {
		return t
	}
	return http.StatusText(p.Status)
}

// instanceID returns a short random occurrence id (8 hex chars) as the
// instance fallback when no request id exists.
func instanceID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown" // crypto/rand unavailable: correlate by path alone
	}
	return hex.EncodeToString(b[:])
}

// GenericInternalProblem returns the canonical generic 500 problem, so
// the internal-error document exists exactly once; never mutate it.
func GenericInternalProblem() Problem {
	return Problem{
		Status: http.StatusInternalServerError,
		Type:   TypeURI("internal-error"),
		Detail: "the request could not be processed at this time",
	}
}

// WriteProblem renders p as a complete RFC 9457 problem response and
// aborts the chain, so a problem answer is always terminal.
func WriteProblem(c *gin.Context, p Problem) {
	instance := p.Instance
	if instance == "" && c.Request != nil {
		// Reuse the RequestID middleware's id: document and logs correlate.
		id, ok := requestid.FromContext(c.Request.Context())
		if !ok {
			id = instanceID()
		}
		instance = c.Request.URL.Path + "#" + id
	}

	// gin's render only fills Content-Type when unset, so set it first.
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

// ProblemFor maps a transport-neutral Kind to its canonical RFC 9457
// document: the single error→HTTP mapping of the API. Validation,
// NotFound and Conflict carry the sentinel's fixed user-safe text;
// Internal and unknown provenance return the generic problem.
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
	case kinds.Conflict:
		return Problem{
			Status: http.StatusConflict,
			Type:   TypeURI("conflict"),
			Detail: detail,
		}
	default:
		return GenericInternalProblem()
	}
}
