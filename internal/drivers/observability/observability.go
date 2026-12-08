// Package observability is the Prometheus driver of the process. It owns the
// metric instruments and implements the observability ports the rest of the
// system depends on.
//
// It lives in drivers because Prometheus is a concrete technology, exactly like
// Postgres or Redis: the ports belong to the layers that need them
// (redirect.Meter in the core, the HTTP adapter's request observer), and this
// package is one implementation of those ports.
package observability

import (
	"net/http"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"urlshortener/internal/redirect"
)

// RequestDuration records one latency observation per finished request,
// labeled by method, route (Gin route pattern, "unmatched" for NoRoute) and status.
var RequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "urlshortener_request_duration_seconds",
	Help:    "HTTP request latency by method, route and status",
	Buckets: prometheus.DefBuckets,
}, []string{"method", "route", "status"})

// RedirectTotal counts redirect resolutions by outcome
// (resolved/not_found/expired/error) and their source of truth (cache hit or not).
var RedirectTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "urlshortener_redirects_total",
	Help: "Redirect resolutions by outcome and cache hit",
}, []string{"result", "cached"})

// RequestRecorder implements the HTTP adapter's request-observer port over the
// latency histogram. The composition root injects it, so no adapter imports
// this package or the metrics library.
type RequestRecorder struct{}

// ObserveRequest records one finished request.
func (RequestRecorder) ObserveRequest(method, route string, status int, seconds float64) {
	RequestDuration.WithLabelValues(method, route, strconv.Itoa(status)).Observe(seconds)
}

// RedirectMeter implements the redirect slice's Meter port over the redirects
// counter.
type RedirectMeter struct{}

// ObserveResolve increments the redirects counter for one resolution.
func (RedirectMeter) ObserveResolve(result string, cached bool) {
	RedirectTotal.WithLabelValues(result, strconv.FormatBool(cached)).Inc()
}

var _ redirect.Meter = RedirectMeter{}

// Handler serves the Prometheus registry for the /metrics endpoint. The HTTP
// adapter mounts whatever http.Handler it is given, so it stays free of the
// metrics library.
func Handler() http.Handler { return promhttp.Handler() }
