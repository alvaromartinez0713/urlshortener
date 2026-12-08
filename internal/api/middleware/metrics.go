package middleware

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/observability"
)

// Metrics records the latency of every request in the Prometheus histogram.
func Metrics() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		observability.RequestDuration.
			WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).
			Observe(time.Since(start).Seconds())
	}
}
