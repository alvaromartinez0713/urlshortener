package observability

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// TestRedirectMeterCounts verifies that the adapter increments the redirects counter by result and cache.
func TestRedirectMeterCounts(t *testing.T) {
	key := func(result, cached string) (string, string) { return result, cached }

	before := testutil.ToFloat64(RedirectTotal.WithLabelValues(key("resolved", "true")))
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
