// Package api owns the HTTP adapter: Gin wiring, middleware and route mounting.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"urlshortener/internal/api/presenter"

	"urlshortener/internal/api/middleware"
	redirectapi "urlshortener/internal/redirect/api"
	shortenapi "urlshortener/internal/shorten/api"
)

// NewRouter builds the Gin engine with the middleware stack, the health endpoint, and problem responses for unknown routes.
func NewRouter(logger *slog.Logger) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery(), middleware.RequestID(), middleware.RequestLogger(logger), middleware.Metrics(), middleware.ProblemRenderer(logger))

	router.GET("/healthz", handleHealthz)

	router.NoRoute(handleProblemNotFound)

	return router
}

// MountReadiness registers GET /readyz, which verifies the database with a short-deadline ping.
type // Pinger is the readiness check port; the pool implements it, keeping the HTTP ring unaware of pgx.
Pinger interface {
	Ping(ctx context.Context) error
}

// MountReadiness registers GET /readyz backed by the given pinger.
func MountReadiness(router *gin.Engine, pinger Pinger) {
	router.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()
		if err := pinger.Ping(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready"})
	})
}

// MountMetrics registers GET /metrics serving the Prometheus registry.
func MountMetrics(router *gin.Engine) {
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))
}

// MountShorten registers the slice's POST /shorten route behind the auth and
// rate-limit guards (S7).
func MountShorten(router *gin.Engine, h *shortenapi.Handler, auth gin.HandlerFunc, limiter gin.HandlerFunc) {
	guarded := router.Group("/", auth, limiter)
	guarded.POST("/shorten", h.Create)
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
