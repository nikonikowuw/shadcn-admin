package auth

import (
	"time"

	"github.com/google/uuid"

	"tianshu/server/internal/modules/auth/internal/authdb"
)

// RegisterRequest validates account registration input.
type RegisterRequest struct {
	Email       string `json:"email" validate:"required,email,max=254"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	DisplayName string `json:"display_name" validate:"required,min=1,max=80"`
}

// LoginRequest validates email/password login input.
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=1,max=128"`
}

// UpdateMeRequest validates profile update input.
type UpdateMeRequest struct {
	DisplayName string `json:"display_name" validate:"required,min=1,max=80"`
}

// ChangePasswordRequest validates self-service password change input.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required,min=1,max=128"`
	NewPassword     string `json:"new_password" validate:"required,min=8,max=72"`
}

// UserResponse is the public API representation of a user with UTC timestamps.
type UserResponse struct {
	ID                uuid.UUID   `json:"id"`
	Email             string      `json:"email"`
	DisplayName       string      `json:"display_name"`
	Role              string      `json:"role"`
	AvatarFileID      *uuid.UUID  `json:"avatar_file_id,omitempty"`
	AvatarURL         string      `json:"avatar_url,omitempty"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
	Roles             []string    `json:"roles"`
	Permissions       []string    `json:"permissions"`
	Menus             []*MenuNode `json:"menus"`
	SessionTTLDisplay string      `json:"session_ttl_display,omitempty"`
}

// MenuNode represents a hierarchical navigation menu item derived from RBAC permissions.
type MenuNode struct {
	ID        uuid.UUID   `json:"id"`
	ParentID  *uuid.UUID  `json:"parent_id"`
	Code      string      `json:"code"`
	Name      string      `json:"name"`
	Path      string      `json:"path"`
	Icon      string      `json:"icon"`
	SortOrder int32       `json:"sort_order"`
	Children  []*MenuNode `json:"children"`
}

// SetupStatusResponse reports whether the system has been initialized with a super_admin.
type SetupStatusResponse struct {
	Initialized bool `json:"initialized"`
}

// SetupRequest is the payload for creating the initial super_admin account.
type SetupRequest struct {
	Email       string `json:"email" validate:"required,email,max=255"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	DisplayName string `json:"display_name" validate:"required,min=1,max=100"`
}

// Response returns a short-lived Bearer access token alongside the user profile.
// The opaque refresh token is transmitted exclusively via an HttpOnly cookie.
type Response struct {
	AccessToken string       `json:"access_token"`
	ExpiresIn   int64        `json:"expires_in"`
	User        UserResponse `json:"user"`
}

// SessionMetadata captures request context persisted with refresh tokens for auditing.
type SessionMetadata struct {
	UserAgent string
	IPAddress string
}

// SessionResult bundles the public auth response with the raw refresh token for cookie writing.
type SessionResult struct {
	Response     Response
	RefreshToken string
	RefreshTTL   time.Duration
}

// ActiveSessionResponse represents an active login session for the current user.
type ActiveSessionResponse struct {
	ID        uuid.UUID `json:"id"`
	UserAgent string    `json:"user_agent"`
	IPAddress string    `json:"ip_address"`
	IsCurrent bool      `json:"is_current"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// SessionsResponse wraps active refresh sessions in a named JSON object.
type SessionsResponse struct {
	Items []ActiveSessionResponse `json:"items"`
}

func toUserResponse(u *authdb.User) UserResponse {
	var avatarURL string
	if u.AvatarFileID != nil && *u.AvatarFileID != uuid.Nil {
		avatarURL = "/api/v1/files/" + u.AvatarFileID.String() + "/download?inline=1"
	}
	return UserResponse{
		ID:           u.ID,
		Email:        u.Email,
		DisplayName:  u.DisplayName,
		AvatarFileID: u.AvatarFileID,
		AvatarURL:    avatarURL,
		CreatedAt:    u.CreatedAt.UTC(),
		UpdatedAt:    u.UpdatedAt.UTC(),
	}
}
