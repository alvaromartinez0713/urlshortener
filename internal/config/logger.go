package config

import (
	"context"
	"log/slog"

	"urlshortener/internal/api/middleware/requestid"
)

// wrap is a slog.Handler decorator that injects the context's request id
// into every record it forwards.

type wrap struct{ inner slog.Handler }

// Wrap returns a handler that adds the request id from each record's context
// as a request_id attribute before delegating to handler. Records without one
// pass through untouched — process-level logs stay uncorrelated.
func Wrap(handler slog.Handler) slog.Handler {
	return wrap{inner: handler}
}

func (w wrap) Enabled(ctx context.Context, level slog.Level) bool {
	return w.inner.Enabled(ctx, level)
}

// Handle injects the request id from ctx (when present) and forwards the
// record. The client request id travels under its own attribute
// (client_request_id), never as the authoritative internal id. The record is
// cloned first: handlers must not mutate records they do not own.
func (w wrap) Handle(ctx context.Context, r slog.Record) error {
	injected := false
	if id, ok := requestid.FromContext(ctx); ok {
		r = r.Clone()
		r.AddAttrs(slog.String("request_id", id))
		injected = true
	}
	if clientID, ok := requestid.ClientFromContext(ctx); ok {
		if !injected {
			r = r.Clone()
		}
		r.AddAttrs(slog.String("client_request_id", clientID))
	}
	return w.inner.Handle(ctx, r)
}

func (w wrap) WithAttrs(attrs []slog.Attr) slog.Handler {
	return wrap{inner: w.inner.WithAttrs(attrs)}
}

func (w wrap) WithGroup(name string) slog.Handler {
	return wrap{inner: w.inner.WithGroup(name)}
}

// logLevel is the live level of the process logger: INFO by default,
// lowerable to WARN in prod once the environment is known.
var logLevel = new(slog.LevelVar)

// LogOptions returns the handler options wired to logLevel, for the JSON
// handler built in the composition root.
func LogOptions() *slog.HandlerOptions {
	return &slog.HandlerOptions{Level: logLevel}
}

// SetWarnLevel lowers the process logger to WARN (prod); the access line and
// INFO records go quiet, failures still log.
func SetWarnLevel() {
	logLevel.Set(slog.LevelWarn)
}
