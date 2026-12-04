package middleware

import (
	"github.com/gin-gonic/gin"

	"urlshortener/internal/api/middleware/requestid"
)

// RequestID adds a server-generated correlation id to each request's context and response header.
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := requestid.NewID()
		ctx := requestid.Put(c.Request.Context(), id)
		if clientID, ok := requestid.Sanitize(c.GetHeader("X-Request-ID")); ok {
			ctx = requestid.PutClient(ctx, clientID)
		}
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}
