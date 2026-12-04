package middleware

import (
	stderrors "errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"urlshortener/internal/api/presenter"
	kinds "urlshortener/internal/errors"
)

// ProblemRenderer is the centralized error middleware: after the handler
// chain returns, each error attached via c.Error is classified by the
// transport-neutral taxonomy (kinds.KindOf) and rendered by
// presenter.ProblemFor — user-safe text for client kinds, the canonical
// generic 500 for Internal and unknown provenance. Every attached error
// is logged in attachment order; the rendered response is the last one
// (last-wins, c.Errors.Last). With no error attached it does nothing.
// A nil logger falls back to slog.Default.
func ProblemRenderer(logger *slog.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}
	return func(c *gin.Context) {
		c.Next()

		if len(c.Errors) == 0 {
			return
		}
		for _, attached := range c.Errors {
			logFailure(c, logger, attached.Err)
		}

		err := c.Errors.Last().Err
		kind, classified := kinds.KindOf(err)
		if !c.Writer.Written() {
			presenter.WriteProblem(c, presenter.ProblemFor(kind, classified))
		}
	}
}

// logFailure emits one structured record for a failed request: WARN for
// client-class (4xx) failures, ERROR for 5xx and unknown-provenance
// errors.
func logFailure(c *gin.Context, logger *slog.Logger, err error) {
	kind, classified := kinds.KindOf(err)
	status := http.StatusInternalServerError
	if classified != nil {
		status = presenter.ProblemFor(kind, classified).Status
	}
	level := slog.LevelError
	if status < 500 {
		level = slog.LevelWarn
	}
	logger.LogAttrs(c.Request.Context(), level, "request error",
		slog.String("method", c.Request.Method),
		slog.String("path", c.Request.URL.Path),
		slog.Int("status", status),
		slog.String("error", err.Error()),
		slog.String("chain", causeChain(err)),
	)
}

// causeChain flattens err's full cause tree into one string:
// errors.Join branches (Unwrap() []error) are walked depth-first, so a
// joined cause is never truncated — fmt's %v prints only the outermost
// message.
func causeChain(err error) string {
	var msgs []string
	var walk func(error)
	type multiUnwrapper interface{ Unwrap() []error }
	walk = func(e error) {
		if e == nil {
			return
		}
		msgs = append(msgs, e.Error())
		if u, ok := e.(multiUnwrapper); ok {
			for _, branch := range u.Unwrap() {
				walk(branch)
			}
			return
		}
		walk(stderrors.Unwrap(e))
	}
	walk(err)
	return strings.Join(msgs, ": ")
}
