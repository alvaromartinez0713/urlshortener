// Package observability owns process metrics (Prometheus) and their names.
package observability

import (
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// RequestDuration records one latency observation per finished request,
// labeled by method, route (Gin route pattern, "unmatched" for NoRoute) and status.
var RequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name:    "urlshortener_request_duration_seconds",
	Help:    "HTTP request latency by method, route and status",
	Buckets: prometheus.DefBuckets,
}, []string{"method", "route", "status"})

// RedirectTotal counts redirect resolutions by outcome
// (resolved/not_found/error) and their source of truth (cache hit or not).
var RedirectTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "urlshortener_redirects_total",
	Help: "Redirect resolutions by outcome and cache hit",
}, []string{"result", "cached"})

// RedirectMeter adapts the redirect slice's Meter port to the Prometheus registry.
// It satisfies the port without importing the core package (plain signature match).
type RedirectMeter struct{}

// ObserveResolve increments the redirects counter for one resolution.
func (RedirectMeter) ObserveResolve(result string, cached bool) {
	RedirectTotal.WithLabelValues(result, strconv.FormatBool(cached)).Inc()
}
