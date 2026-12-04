// Package dto holds the HTTP API presentation types of the shorten
// slice: the request and response shapes of the create endpoint.
package dto

// CreateRequest is the create request shape: {"url": "..."}.
type CreateRequest struct {
	URL string `json:"url"`
}

// CreateResponse is the create response shape: {"code", "short_url"}.
type CreateResponse struct {
	Code     string `json:"code"`
	ShortURL string `json:"short_url"`
}
