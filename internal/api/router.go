// Package api owns the HTTP adapter: Gin wiring, middleware, and the
// mounting point for vertical slices. It contains no business logic —
// handlers live in their own slice packages and are registered here.
package api

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api/presenter"

	"urlshortener/internal/api/middleware"
	redirectapi "urlshortener/internal/redirect/api"
	shortenapi "urlshortener/internal/shorten/api"
)

// NewRouter builds the Gin engine with the base middleware stack, the
// health endpoint, and JSON problem-details responses for unknown routes.
// A nil logger falls back to slog.Default.
//
// Middleware order, outermost first: gin.Recovery (panic barrier, never
// attaches a c.Error), RequestID (correlation — one id shared by the
// access log, error log and problem documents), RequestLogger (outer, so
// the access line records the final status), ProblemRenderer (innermost,
// the single error choke point).
func NewRouter(logger *slog.Logger) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery(), middleware.RequestID(), middleware.RequestLogger(logger), middleware.ProblemRenderer(logger))

	router.GET("/healthz", handleHealthz)

	//: unknown routes answer as JSON problem details, never an HTML default
	// page; no c.Error is attached and the middleware does not double-render.
	router.NoRoute(handleProblemNotFound)

	return router
}

// MountShorten registers the slice's POST /shorten route.
func MountShorten(router *gin.Engine, h *shortenapi.Handler) {
	router.POST("/shorten", h.Create)
}

// MountRedirect registers GET /:code.
func MountRedirect(router *gin.Engine, h *redirectapi.Handler) {
	router.GET("/:code", h.Redirect)
}

func handleHealthz(c *gin.Context) {
	//: liveness of the process, not readiness of its dependencies.
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// handleProblemNotFound answers unknown routes with an RFC 9457 problem
// document.
func handleProblemNotFound(c *gin.Context) {
	presenter.WriteProblem(c, presenter.Problem{
		Status: http.StatusNotFound,
		Type:   presenter.TypeURI("route-not-found"),
		Detail: "the requested route does not exist",
	})
}
