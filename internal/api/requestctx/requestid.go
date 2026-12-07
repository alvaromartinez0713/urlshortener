// Package requestctx carries request-scoped values through the context: the server correlation id, the sanitized client id, and future request-scoped additions.
package requestctx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

const maxIncomingLength = 64

type ctxKey struct{}

type clientCtxKey struct{}

// Put returns a copy of ctx carrying the request id.
func Put(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext returns the request id stored by Put, and whether present.
func FromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(ctxKey{}).(string)
	return id, ok
}

// PutClient returns a copy of ctx carrying the sanitized client-supplied correlation id.
func PutClient(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, clientCtxKey{}, id)
}

// ClientFromContext returns the client-supplied id from PutClient, and whether present.
func ClientFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(clientCtxKey{}).(string)
	return id, ok
}

// NewID returns a short random request id.
func NewID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}

// Sanitize returns the incoming X-Request-ID unchanged with true when it is acceptable, and false otherwise.
func Sanitize(incoming string) (string, bool) {
	if incoming == "" || len(incoming) > maxIncomingLength {
		return "", false
	}
	for _, r := range incoming {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '.', r == '_', r == '-':
		default:
			return "", false
		}
	}
	return incoming, true
}
