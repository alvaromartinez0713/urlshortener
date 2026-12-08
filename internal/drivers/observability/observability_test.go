package observability

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// TestRedirectMeterCounts verifies that the adapter increments the redirects counter by result and cache.
func TestRedirectMeterCounts(t *testing.T) {
	before := testutil.ToFloat64(RedirectTotal.WithLabelValues("resolved", "true"))
	RedirectMeter{}.ObserveResolve("resolved", true)
	if got := testutil.ToFloat64(RedirectTotal.WithLabelValues("resolved", "true")); got != before+1 {
		t.Fatalf("counter resolved/cached=true: got %f, want %f", got, before+1)
	}

	before = testutil.ToFloat64(RedirectTotal.WithLabelValues("not_found", "false"))
	RedirectMeter{}.ObserveResolve("not_found", false)
	if got := testutil.ToFloat64(RedirectTotal.WithLabelValues("not_found", "false")); got != before+1 {
		t.Fatalf("counter not_found/cached=false: got %f, want %f", got, before+1)
	}
}

// TestRequestRecorderCollects verifies that the port implementation feeds the
// latency histogram, and that the port is what the HTTP adapter consumes: the
// recorder must satisfy the observer interface the middleware declares.
func TestRequestRecorderCollects(t *testing.T) {
	before := testutil.CollectAndCount(RequestDuration, "urlshortener_request_duration_seconds")

	RequestRecorder{}.ObserveRequest("POST", "/shorten", 201, 0.012)
	RequestRecorder{}.ObserveRequest("POST", "/shorten", 201, 0.031)

	after := testutil.CollectAndCount(RequestDuration, "urlshortener_request_duration_seconds")
	if after <= before {
		t.Fatalf("histogram series not collected: before %d, after %d", before, after)
	}

	// Repeated observations of the same labels must accumulate in one series,
	// not multiply it: two observations on one label set, one series.
	RequestRecorder{}.ObserveRequest("POST", "/shorten", 201, 0.004)
	if got := testutil.CollectAndCount(RequestDuration, "urlshortener_request_duration_seconds"); got != after {
		t.Fatalf("same label set created a new series: got %d, want %d", got, after)
	}
}

// guard is a compile-time assertion that the driver carries the port shape the
// HTTP adapter expects, without the adapter importing this package.
type guard interface {
	ObserveRequest(method, route string, status int, seconds float64)
}

var _ guard = RequestRecorder{}

// TestHandlerServesRegistry verifies the driver exposes the registry for the
// /metrics endpoint, including the metrics this package owns.
func TestHandlerServesRegistry(t *testing.T) {
	// A vector with no observations exposes no series, so record one first:
	// the test must not depend on another test having done it.
	RequestRecorder{}.ObserveRequest("GET", "/registry-check", 200, 0.001)

	rec := httptest.NewRecorder()
	Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))

	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	text := string(body)
	// go_goroutines belongs to the default collector set; the second name is
	// ours, proving this package's instruments reach the exposed registry.
	for _, want := range []string{"go_goroutines", "urlshortener_request_duration_seconds"} {
		if !strings.Contains(text, want) {
			t.Fatalf("registry does not expose %q", want)
		}
	}
}
