package requestctx

import (
	"context"
	"log/slog"
)

type wrapHandler struct{ inner slog.Handler }

// WrapLogHandler returns a handler that injects the record context's request
// ids as attributes, then delegates. It lives beside the context keys it reads:
// the API ring owns request-correlation, config stays knobs-only.
func WrapLogHandler(handler slog.Handler) slog.Handler {
	return wrapHandler{inner: handler}
}

func (w wrapHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return w.inner.Enabled(ctx, level)
}

// Handle injects the request id from ctx as a request_id attribute before forwarding the record.
func (w wrapHandler) Handle(ctx context.Context, r slog.Record) error {
	injected := false
	if id, ok := FromContext(ctx); ok {
		r = r.Clone()
		r.AddAttrs(slog.String("request_id", id))
		injected = true
	}
	if clientID, ok := ClientFromContext(ctx); ok {
		if !injected {
			r = r.Clone()
		}
		r.AddAttrs(slog.String("client_request_id", clientID))
	}
	return w.inner.Handle(ctx, r)
}

func (w wrapHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return wrapHandler{inner: w.inner.WithAttrs(attrs)}
}

func (w wrapHandler) WithGroup(name string) slog.Handler {
	return wrapHandler{inner: w.inner.WithGroup(name)}
}
