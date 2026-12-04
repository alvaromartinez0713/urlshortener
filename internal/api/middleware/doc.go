// Package middleware holds the api layer's cross-cutting HTTP middleware:
// the centralized error handler and the slog request logger. It is its own
// subpackage of internal/api so slice-internal tests can wire the real
// middleware into their handler-test routers without an import cycle.

package middleware
