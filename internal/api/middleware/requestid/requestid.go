// Package requestid owns the request-correlation identity: a short
// random id per request, optionally honored from an incoming X-Request-ID
// header, carried in the context and injected into every slog record. It
// is a pure platform package — no framework, no HTTP.
package requestid

import (
	"context"
	"crypto/rand"
	"encoding/hex"
)

// maxIncomingLength bounds how much of an attacker-controlled
// X-Request-ID may be honored; longer input is rejected.
const maxIncomingLength = 64

// ctxKey is unexported so only this package can store or read the id;
// clientCtxKey is a distinct type so the two identities never blur.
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

// PutClient returns a copy of ctx carrying the client-supplied
// correlation id (a sanitized incoming X-Request-ID), purely for the
// client's cross-system correlation.
func PutClient(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, clientCtxKey{}, id)
}

// ClientFromContext returns the client-supplied id from PutClient, and
// whether present.
func ClientFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(clientCtxKey{}).(string)
	return id, ok
}

// NewID returns a short random request id: 8 crypto/rand bytes as 16
// lowercase hex characters. If crypto/rand is unavailable it returns
// "unknown": correlation degrades to path-only instead of failing.
func NewID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}

// Sanitize reports whether an incoming X-Request-ID value may be
// honored, returning it unchanged on acceptance: 1-64 characters over
// [A-Za-z0-9._-]. Anything else is rejected and a fresh id is generated
// — attacker bytes are never echoed into logs or response headers.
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
