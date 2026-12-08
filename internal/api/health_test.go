package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// fakePinger is the stub of the readiness health check.
type fakePinger struct{ err error }

func (f fakePinger) Ping(ctx context.Context) error { return f.err }

func newTestRouter(pinger Pinger) http.Handler {
	gin.SetMode(gin.TestMode)
	router := NewRouter(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	MountReadiness(router, pinger)
	MountMetrics(router)
	return router
}

func do(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestHealthzStillOK pins the unchanged behavior of /healthz: always 200 and static.
func TestHealthzStillOK(t *testing.T) {
	rec := do(t, newTestRouter(fakePinger{err: errors.New("db down")}), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz: status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); strings.Contains(body, "unavailable") {
		t.Fatalf("healthz must not depend on the database, body = %q", body)
	}
}

// TestReadyzOk verifies the readiness check with the healthy database.
func TestReadyzOk(t *testing.T) {
	rec := do(t, newTestRouter(fakePinger{}), http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz ok: status = %d, want 200, body = %q", rec.Code, rec.Body.String())
	}
}

// TestReadyzUnavailable verifies 503 when the database does not respond.
func TestReadyzUnavailable(t *testing.T) {
	rec := do(t, newTestRouter(fakePinger{err: errors.New("boom")}), http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz fail: status = %d, want 503, body = %q", rec.Code, rec.Body.String())
	}
}

// TestMetricsServesPrometheus verifies that /metrics exposes the registry and that the request middleware records.
func TestMetricsServesPrometheus(t *testing.T) {
	h := newTestRouter(fakePinger{})
	_ = do(t, h, http.MethodGet, "/healthz") // a request so the middleware records
	rec := do(t, h, http.MethodGet, "/metrics")
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "urlshortener_request") {
		t.Fatalf("metrics does not expose the urlshortener_request metric: %q", body)
	}
}
