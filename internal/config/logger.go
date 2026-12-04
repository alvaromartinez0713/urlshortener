package config

import (
	"context"
	"log/slog"

	"urlshortener/internal/api/middleware/requestid"
)

type wrap struct{ inner slog.Handler }

// Wrap returns a handler that adds the record context's request_id attribute and delegates to handler.
func Wrap(handler slog.Handler) slog.Handler {
	return wrap{inner: handler}
}

func (w wrap) Enabled(ctx context.Context, level slog.Level) bool {
	return w.inner.Enabled(ctx, level)
}

// Handle injects the request id from ctx as a request_id attribute before forwarding the record.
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

var logLevel = new(slog.LevelVar)

// LogOptions returns the handler options wired to logLevel.
func LogOptions() *slog.HandlerOptions {
	return &slog.HandlerOptions{Level: logLevel}
}

// SetWarnLevel lowers the process logger to WARN.
func SetWarnLevel() {
	logLevel.Set(slog.LevelWarn)
}
