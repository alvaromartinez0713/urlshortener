package middleware

import (
	"time"

	"github.com/gin-gonic/gin"
)

// RequestObserver records one finished request's latency. This is the port the
// HTTP adapter depends on: the composition root injects the concrete driver, so
// internal/api never imports a metrics library or a driver package.
type RequestObserver interface {
	ObserveRequest(method, route string, status int, seconds float64)
}

// Metrics records the latency of every request through the injected observer.
// A nil observer disables the middleware, which keeps the router usable in
// tests and in deployments that export no metrics.
func Metrics(observer RequestObserver) gin.HandlerFunc {
	if observer == nil {
		return func(c *gin.Context) { c.Next() }
	}

	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		observer.ObserveRequest(c.Request.Method, route, c.Writer.Status(), time.Since(start).Seconds())
	}
}
