// Package dto holds the HTTP API presentation types of the shorten slice.
package dto

// CreateRequest is the JSON body of the create request.
type CreateRequest struct {
	URL string `json:"url"`
}

// CreateResponse is the JSON body of the create response.
type CreateResponse struct {
	Code     string `json:"code"`
	ShortURL string `json:"short_url"`
}
