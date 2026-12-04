package middleware

import (
	"github.com/gin-gonic/gin"

	"urlshortener/internal/api/middleware/requestid"
)

// RequestID is the correlation middleware, registered right after
// gin.Recovery so every later middleware, handler and logger sees a
// request context carrying the id.
//
// Trust boundary: the client never chooses the id (always server-
// generated); a sanitized incoming X-Request-ID is kept separately as
// client_request_id for cross-system correlation, and an invalid or
// absent one is simply absent — attacker bytes are never echoed.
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
