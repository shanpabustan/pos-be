package model

import (
	"golang-template-v3.2/internal/shared/security"

	"github.com/google/uuid"
)

// ----- requests -----

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=256"`
	// Optional: bind straight to one tenant and receive an access token.
	TenantSlug string `json:"tenant_slug" validate:"omitempty,max=100"`
}

type SwitchTenantRequest struct {
	TenantID uuid.UUID `json:"tenant_id" validate:"required"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// ----- responses -----

type TokenPair struct {
	AccessToken  security.IssuedToken `json:"access_token"`
	RefreshToken security.IssuedToken `json:"refresh_token"`
	TenantID     uuid.UUID            `json:"tenant_id"`
	MembershipID uuid.UUID            `json:"membership_id"`
}

type LoginResponse struct {
	User        User                 `json:"user"`
	UserToken   security.IssuedToken `json:"user_token"`
	Memberships []MembershipOption   `json:"memberships"`
	// Set when the user has exactly one tenant or tenant_slug was given.
	Session *TokenPair `json:"session,omitempty"`
}

type MeResponse struct {
	User          User       `json:"user"`
	TenantID      *uuid.UUID `json:"tenant_id,omitempty"`
	MembershipID  *uuid.UUID `json:"membership_id,omitempty"`
	LocationScope string     `json:"location_scope,omitempty"`
	Permissions   []string   `json:"permissions,omitempty"`
	Modules       []string   `json:"modules,omitempty"`
	// SupportSessionID is set when a platform admin is acting in the tenant
	// (the UI shows a "support session" banner).
	SupportSessionID *uuid.UUID `json:"support_session_id,omitempty"`
}
