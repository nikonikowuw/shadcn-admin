package apikey

import (
	"time"

	"github.com/google/uuid"
)

// CreateRequest defines the payload to issue a new personal API key.
type CreateRequest struct {
	Name          string   `json:"name" validate:"required,min=1,max=100"`
	Scopes        []string `json:"scopes" validate:"required,min=1,dive,required"`
	ExpiresInDays *int     `json:"expires_in_days" validate:"omitempty,min=1,max=3650"`
}

// Response represents a persisted API key without its secret hash.
type Response struct {
	ID         uuid.UUID  `json:"id"`
	UserID     uuid.UUID  `json:"user_id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	KeySuffix  string     `json:"key_suffix"`
	Scopes     []string   `json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// ListResponse wraps a user's API keys in a named JSON object.
type ListResponse struct {
	Items []Response `json:"items"`
}

// CreateResponse includes the raw secret key, returned only once at creation time.
type CreateResponse struct {
	Response
	RawKey string `json:"raw_key"`
}

// ValidatedKey holds the authenticated identity and effective scopes of an API key.
type ValidatedKey struct {
	KeyID  uuid.UUID
	UserID uuid.UUID
	Scopes []string
}
