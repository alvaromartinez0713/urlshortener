// Package api owns the HTTP adapter: Gin wiring, middleware and route mounting.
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

// NewRouter builds the Gin engine with the middleware stack, the health endpoint, and problem responses for unknown routes.
func NewRouter(logger *slog.Logger) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery(), middleware.RequestID(), middleware.RequestLogger(logger), middleware.ProblemRenderer(logger))

	router.GET("/healthz", handleHealthz)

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
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func handleProblemNotFound(c *gin.Context) {
	presenter.WriteProblem(c, presenter.Problem{
		Status: http.StatusNotFound,
		Type:   presenter.TypeURI("route-not-found"),
		Detail: "the requested route does not exist",
	})
}
