// Package model holds the auth module's DB rows (entities) and DTOs.
package model

import (
	"github.com/google/uuid"
)

// ----- entities (rows scanned from SQL) -----

type UserCredential struct {
	ID           uuid.UUID `gorm:"column:id"`
	Email        string    `gorm:"column:email"`
	DisplayName  string    `gorm:"column:display_name"`
	PasswordHash *string   `gorm:"column:password_hash"`
	Status       string    `gorm:"column:status"`
}

type User struct {
	ID          uuid.UUID `json:"id" gorm:"column:id"`
	Email       *string   `json:"email" gorm:"column:email"`
	Phone       *string   `json:"phone" gorm:"column:phone"`
	DisplayName string    `json:"display_name" gorm:"column:display_name"`
	Locale      *string   `json:"locale" gorm:"column:locale"`
	Status      string    `json:"status" gorm:"column:status"`
}

type MembershipOption struct {
	MembershipID      uuid.UUID  `json:"membership_id" gorm:"column:membership_id"`
	TenantID          uuid.UUID  `json:"tenant_id" gorm:"column:tenant_id"`
	TenantSlug        string     `json:"tenant_slug" gorm:"column:tenant_slug"`
	TenantName        string     `json:"tenant_name" gorm:"column:tenant_name"`
	TenantStatus      string     `json:"tenant_status" gorm:"column:tenant_status"`
	DefaultLocationID *uuid.UUID `json:"default_location_id" gorm:"column:default_location_id"`
}

// ResolvedMembership is the per-request authorization snapshot.
type ResolvedMembership struct {
	MembershipID      uuid.UUID  `gorm:"column:membership_id"`
	DefaultLocationID *uuid.UUID `gorm:"column:default_location_id"`
	LocationScope     string     `gorm:"column:location_scope"`
	Permissions       string     `gorm:"column:permissions"` // comma-separated
	Modules           string     `gorm:"column:modules"`     // comma-separated
}

type APIKeyRecord struct {
	TenantID     uuid.UUID `gorm:"column:tenant_id"`
	KeyID        uuid.UUID `gorm:"column:key_id"`
	KeyHash      string    `gorm:"column:key_hash"`
	APIClientID  uuid.UUID `gorm:"column:api_client_id"`
	OrgUnitID    uuid.UUID `gorm:"column:org_unit_id"`
	IsRoot       bool      `gorm:"column:is_root"`
	Scopes       string    `gorm:"column:scopes"` // comma-separated
	TenantStatus string    `gorm:"column:tenant_status"`
}

type TenantScopeExtras struct {
	LocationScope string `gorm:"column:location_scope"`
	Modules       string `gorm:"column:modules"`
}
