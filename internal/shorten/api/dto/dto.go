// Package dto holds the HTTP API presentation types of the shorten
// slice: the request and response shapes of the create endpoint.
package dto

// CreateRequest is the create request shape: {"url": "..."}.
type CreateRequest struct {
	URL string `json:"url"`
}

// CreateResponse is the create response shape: the code and the public
// short URL composed by the API presentation.
type CreateResponse struct {
	Code     string `json:"code"`
	ShortURL string `json:"short_url"`
}
