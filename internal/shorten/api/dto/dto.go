package dto

import "time"

// CreateRequest is the JSON body of the create request.
type CreateRequest struct {
	URL       string     `json:"url"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"` // RFC3339; nil = never expires
}

// CreateResponse is the JSON body of the create response.
type CreateResponse struct {
	Code      string     `json:"code"`
	ShortURL  string     `json:"short_url"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}
