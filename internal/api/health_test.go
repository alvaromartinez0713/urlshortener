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

// recordingObserver captures the request observations the middleware reports
// through its port, without the adapter depending on any metrics library.
type recordingObserver struct {
	methods []string
	routes  []string
	calls   int
}

func (o *recordingObserver) ObserveRequest(method, route string, _ int, _ float64) {
	o.calls++
	o.methods = append(o.methods, method)
	o.routes = append(o.routes, route)
}

func newTestRouter(pinger Pinger) http.Handler {
	return newTestRouterWith(pinger, nil)
}

// stubMetricsHandler stands in for the injected metrics handler; the adapter
// only has to mount whatever it receives.
var stubMetricsHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("# serves the injected registry\n"))
})

func newTestRouterWith(pinger Pinger, observer *recordingObserver) http.Handler {
	gin.SetMode(gin.TestMode)
	router := NewRouter(slog.New(slog.NewTextHandler(os.Stdout, nil)), observer)
	MountReadiness(router, pinger)
	MountMetrics(router, stubMetricsHandler)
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

// TestMetricsMountsInjectedHandler pins the wiring: /metrics serves exactly the
// handler the composition root injects, without this adapter knowing the library.
func TestMetricsMountsInjectedHandler(t *testing.T) {
	rec := do(t, newTestRouter(fakePinger{}), http.MethodGet, "/metrics")
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "serves the injected registry") {
		t.Fatalf("metrics did not mount the injected handler: %q", body)
	}
}

// TestMiddlewareReportsToInjectedObserver pins the injection contract: the
// router reports every finished request to the observer the composition root
// supplies, with the matched route pattern and the final status.
func TestMiddlewareReportsToInjectedObserver(t *testing.T) {
	obs := &recordingObserver{}
	h := newTestRouterWith(fakePinger{}, obs)

	do(t, h, http.MethodGet, "/healthz")
	do(t, h, http.MethodGet, "/readyz")

	if obs.calls != 2 {
		t.Fatalf("observer calls = %d, want 2", obs.calls)
	}
	if obs.methods[0] != http.MethodGet || obs.routes[0] != "/healthz" {
		t.Fatalf("first observation = (%s, %s), want (GET, /healthz)", obs.methods[0], obs.routes[0])
	}
	if obs.routes[1] != "/readyz" {
		t.Fatalf("second route = %q, want /readyz", obs.routes[1])
	}
}

// TestMiddlewareWithoutObserverIsNoop verifies a nil observer leaves the router
// fully functional, which is what tests and metric-free deployments rely on.
func TestMiddlewareWithoutObserverIsNoop(t *testing.T) {
	rec := do(t, newTestRouter(fakePinger{}), http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("nil observer broke routing: status = %d", rec.Code)
	}
}
