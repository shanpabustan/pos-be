// Package model: platform console (super admin) entities and DTOs.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"
	"golang-template-v3.2/internal/shared/security"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------ auth --

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,max=256"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type Session struct {
	AccessToken  security.IssuedToken `json:"access_token"`
	RefreshToken security.IssuedToken `json:"refresh_token"`
	Admin        Admin                `json:"admin"`
}

type Admin struct {
	UserID      uuid.UUID  `json:"user_id" gorm:"column:user_id"`
	Email       *string    `json:"email" gorm:"column:email"`
	DisplayName string     `json:"display_name" gorm:"column:display_name"`
	Role        string     `json:"role" gorm:"column:role"`
	Status      string     `json:"status" gorm:"column:status"`
	LastLoginAt *time.Time `json:"last_login_at" gorm:"column:last_login_at"`
	CreatedAt   time.Time  `json:"created_at" gorm:"column:created_at"`
	Version     int        `json:"version" gorm:"column:version"`
}

// AdminCredential is read on the platform pool only.
type AdminCredential struct {
	UserID       uuid.UUID `gorm:"column:user_id"`
	PasswordHash *string   `gorm:"column:password_hash"`
	UserStatus   string    `gorm:"column:user_status"`
	Role         *string   `gorm:"column:role"`
	AdminStatus  *string   `gorm:"column:admin_status"`
}

type CreateAdminRequest struct {
	Email       string `json:"email" validate:"required,email,max=254"`
	DisplayName string `json:"display_name" validate:"omitempty,max=120"`
	Password    string `json:"password,omitempty" validate:"omitempty,min=10,max=256"`
	Role        string `json:"role" validate:"required,oneof=super_admin support billing"`
}

type CreateAdminResult struct {
	Admin
	TemporaryPassword *string `json:"temporary_password,omitempty"`
}

type UpdateAdminRequest struct {
	Version int     `json:"version" validate:"required,min=1"`
	Role    *string `json:"role,omitempty" validate:"omitempty,oneof=super_admin support billing"`
	Status  *string `json:"status,omitempty" validate:"omitempty,oneof=active disabled"`
}

// --------------------------------------------------------------- tenants --

type TenantFilter struct {
	Q      string `query:"q" validate:"omitempty,max=100"`
	Status string `query:"status" validate:"omitempty,oneof=trial active suspended closed"`
}

type Tenant struct {
	ID                 uuid.UUID  `json:"id" gorm:"column:id"`
	Slug               string     `json:"slug" gorm:"column:slug"`
	Name               string     `json:"name" gorm:"column:name"`
	Status             string     `json:"status" gorm:"column:status"`
	SuspendedReason    *string    `json:"suspended_reason" gorm:"column:suspended_reason"`
	CountryCode        string     `json:"country_code" gorm:"column:country_code"`
	BaseCurrency       string     `json:"base_currency" gorm:"column:base_currency"`
	DefaultTimezone    string     `json:"default_timezone" gorm:"column:default_timezone"`
	DefaultLocale      string     `json:"default_locale" gorm:"column:default_locale"`
	PlanCode           *string    `json:"plan_code" gorm:"column:plan_code"`
	SubscriptionStatus *string    `json:"subscription_status" gorm:"column:subscription_status"`
	PeriodEnd          *time.Time `json:"current_period_end" gorm:"column:current_period_end"`
	Locations          int        `json:"locations" gorm:"column:locations"`
	Terminals          int        `json:"terminals" gorm:"column:terminals"`
	PairedDevices      int        `json:"paired_devices" gorm:"column:paired_devices"`
	Members            int        `json:"members" gorm:"column:members"`
	CreatedAt          time.Time  `json:"created_at" gorm:"column:created_at"`
	Version            int        `json:"version" gorm:"column:version"`
}

type TenantDetail struct {
	Tenant
	Features []Feature `json:"features"`
	Owners   []Member  `json:"owners"`
}

type Feature struct {
	Code      string           `json:"code" gorm:"column:code"`
	Name      string           `json:"name" gorm:"column:name"`
	IsCore    bool             `json:"is_core" gorm:"column:is_core"`
	DependsOn pgtype.TextArray `json:"depends_on" gorm:"column:depends_on"`
	Enabled   bool             `json:"enabled" gorm:"column:enabled"`
}

type Member struct {
	MembershipID uuid.UUID `json:"membership_id" gorm:"column:membership_id"`
	UserID       uuid.UUID `json:"user_id" gorm:"column:user_id"`
	Email        *string   `json:"email" gorm:"column:email"`
	DisplayName  string    `json:"display_name" gorm:"column:display_name"`
	Status       string    `json:"status" gorm:"column:status"`
}

type ProvisionOwner struct {
	Email       string `json:"email" validate:"required,email,max=254"`
	DisplayName string `json:"display_name,omitempty" validate:"omitempty,max=120"`
	// Password is optional; without one a new owner gets a temporary password
	// (returned once). An existing user keeps their password.
	Password string `json:"password,omitempty" validate:"omitempty,min=10,max=256"`
}

type ProvisionLegalEntity struct {
	RegisteredName  string `json:"registered_name,omitempty" validate:"omitempty,max=200"`
	TaxID           string `json:"tax_id,omitempty" validate:"omitempty,max=40"`
	IsVATRegistered *bool  `json:"is_vat_registered,omitempty"`
}

type ProvisionLocation struct {
	Code         string `json:"code" validate:"required,max=30"`
	Name         string `json:"name" validate:"required,max=120"`
	LocationType string `json:"location_type,omitempty" validate:"omitempty,oneof=store warehouse commissary"`
}

type ProvisionTerminal struct {
	Code string `json:"code,omitempty" validate:"omitempty,max=30"`
	Name string `json:"name,omitempty" validate:"omitempty,max=120"`
}

type ProvisionRequest struct {
	Slug         string                `json:"slug" validate:"required,min=3,max=50"`
	Name         string                `json:"name" validate:"required,max=200"`
	CountryCode  string                `json:"country_code" validate:"required,len=2"`
	Status       string                `json:"status,omitempty" validate:"omitempty,oneof=trial active"`
	BaseCurrency string                `json:"base_currency,omitempty" validate:"omitempty,len=3"`
	Timezone     string                `json:"timezone,omitempty" validate:"omitempty,max=60"`
	Locale       string                `json:"locale,omitempty" validate:"omitempty,max=10"`
	PlanCode     string                `json:"plan_code,omitempty" validate:"omitempty,max=40"`
	Modules      []string              `json:"modules,omitempty" validate:"omitempty,max=20,dive,max=40"`
	VATRate      *decimal.Decimal      `json:"vat_rate,omitempty"`
	Owner        ProvisionOwner        `json:"owner" validate:"required"`
	LegalEntity  *ProvisionLegalEntity `json:"legal_entity,omitempty"`
	Location     *ProvisionLocation    `json:"location,omitempty"`
	Terminal     *ProvisionTerminal    `json:"terminal,omitempty"`
}

type ProvisionResult struct {
	TenantID          uuid.UUID  `json:"tenant_id"`
	Slug              string     `json:"slug"`
	OrgRootID         uuid.UUID  `json:"org_root_id"`
	LegalEntityID     uuid.UUID  `json:"legal_entity_id"`
	OwnerUserID       uuid.UUID  `json:"owner_user_id"`
	OwnerCreated      bool       `json:"owner_created"`
	OwnerMembershipID uuid.UUID  `json:"owner_membership_id"`
	PriceListID       uuid.UUID  `json:"price_list_id"`
	LocationID        *uuid.UUID `json:"location_id"`
	TerminalID        *uuid.UUID `json:"terminal_id"`
	Modules           []string   `json:"modules"`
	// TemporaryPassword is returned once when a new owner had no password.
	TemporaryPassword *string `json:"temporary_password,omitempty"`
}

type UpdateTenantRequest struct {
	Version         int     `json:"version" validate:"required,min=1"`
	Name            *string `json:"name,omitempty" validate:"omitempty,max=200"`
	Status          *string `json:"status,omitempty" validate:"omitempty,oneof=trial active suspended closed"`
	DefaultTimezone *string `json:"default_timezone,omitempty" validate:"omitempty,max=60"`
	DefaultLocale   *string `json:"default_locale,omitempty" validate:"omitempty,max=10"`
}

type FeatureToggle struct {
	Code    string `json:"code" validate:"required,max=40"`
	Enabled bool   `json:"enabled"`
}

type SetFeaturesRequest struct {
	Modules []FeatureToggle `json:"modules" validate:"required,min=1,max=30,dive"`
}

// ------------------------------------------------------------ plans --

type Plan struct {
	ID              uuid.UUID        `json:"id" gorm:"column:id"`
	Code            string           `json:"code" gorm:"column:code"`
	Name            string           `json:"name" gorm:"column:name"`
	Limits          pgtype.JSON      `json:"limits" gorm:"column:limits"`
	IncludedModules pgtype.TextArray `json:"included_modules" gorm:"column:included_modules"`
	IsActive        bool             `json:"is_active" gorm:"column:is_active"`
	Tenants         int              `json:"tenants" gorm:"column:tenants"`
	Price           decimal.Decimal  `json:"price" gorm:"column:price"`
	CurrencyCode    string           `json:"currency_code" gorm:"column:currency_code"`
	BillingPeriod   string           `json:"billing_period" gorm:"column:billing_period"`
	TrialDays       int              `json:"trial_days" gorm:"column:trial_days"`
	GraceDays       int              `json:"grace_days" gorm:"column:grace_days"`
	Description     *string          `json:"description" gorm:"column:description"`
	Version         int              `json:"version" gorm:"column:version"`
}

type CreatePlanRequest struct {
	Code            string          `json:"code" validate:"required,max=40"`
	Name            string          `json:"name" validate:"required,max=120"`
	Limits          map[string]any  `json:"limits,omitempty"`
	IncludedModules []string        `json:"included_modules,omitempty" validate:"omitempty,max=20,dive,max=40"`
	Price           decimal.Decimal `json:"price" validate:"dgte0"`
	CurrencyCode    string          `json:"currency_code,omitempty" validate:"omitempty,len=3"`
	BillingPeriod   string          `json:"billing_period,omitempty" validate:"omitempty,oneof=monthly yearly"`
	TrialDays       *int            `json:"trial_days,omitempty" validate:"omitempty,min=0,max=365"`
	GraceDays       *int            `json:"grace_days,omitempty" validate:"omitempty,min=0,max=90"`
	Description     string          `json:"description,omitempty" validate:"omitempty,max=500"`
}

type SetSubscriptionRequest struct {
	PlanCode  string     `json:"plan_code" validate:"required,max=40"`
	Status    string     `json:"status,omitempty" validate:"omitempty,oneof=trialing active past_due cancelled expired"`
	PeriodEnd *time.Time `json:"current_period_end,omitempty"`
	// ApplyModules turns on the plan's included modules (never turns any off).
	ApplyModules bool `json:"apply_modules,omitempty"`
}

// ------------------------------------------------------ support sessions --

type OpenSupportRequest struct {
	Reason  string `json:"reason" validate:"required,min=3,max=500"`
	Minutes int    `json:"minutes,omitempty" validate:"omitempty,min=5,max=480"`
}

type SupportSession struct {
	ID          uuid.UUID  `json:"id" gorm:"column:id"`
	TenantID    uuid.UUID  `json:"tenant_id" gorm:"column:tenant_id"`
	TenantSlug  string     `json:"tenant_slug" gorm:"column:tenant_slug"`
	TenantName  string     `json:"tenant_name" gorm:"column:tenant_name"`
	AdminUserID uuid.UUID  `json:"admin_user_id" gorm:"column:admin_user_id"`
	AdminEmail  *string    `json:"admin_email" gorm:"column:admin_email"`
	Membership  uuid.UUID  `json:"membership_id" gorm:"column:membership_id"`
	Reason      string     `json:"reason" gorm:"column:reason"`
	StartedAt   time.Time  `json:"started_at" gorm:"column:started_at"`
	ExpiresAt   time.Time  `json:"expires_at" gorm:"column:expires_at"`
	EndedAt     *time.Time `json:"ended_at" gorm:"column:ended_at"`
	Active      bool       `json:"active" gorm:"column:active"`
}

type SupportSessionFilter struct {
	TenantID   *uuid.UUID `query:"tenant_id"`
	ActiveOnly bool       `query:"active_only"`
}

// SupportAccess is what the console hands to the Back Office: a tenant access
// token valid until the session expires. There is no refresh token.
type SupportAccess struct {
	Session     SupportSession       `json:"session"`
	AccessToken security.IssuedToken `json:"access_token"`
}

// ------------------------------------------------------------ terminals --

type TerminalRow struct {
	ID              uuid.UUID  `json:"id" gorm:"column:id"`
	LocationID      uuid.UUID  `json:"location_id" gorm:"column:location_id"`
	LocationCode    string     `json:"location_code" gorm:"column:location_code"`
	LocationName    string     `json:"location_name" gorm:"column:location_name"`
	Code            string     `json:"code" gorm:"column:code"`
	Name            string     `json:"name" gorm:"column:name"`
	TerminalType    string     `json:"terminal_type" gorm:"column:terminal_type"`
	Status          string     `json:"status" gorm:"column:status"`
	AppVersion      *string    `json:"app_version" gorm:"column:app_version"`
	LastSeenAt      *time.Time `json:"last_seen_at" gorm:"column:last_seen_at"`
	DeviceID        *uuid.UUID `json:"device_id" gorm:"column:device_id"`
	DeviceName      *string    `json:"device_name" gorm:"column:device_name"`
	DevicePairedAt  *time.Time `json:"device_paired_at" gorm:"column:device_paired_at"`
	DeviceLastSeen  *time.Time `json:"device_last_seen_at" gorm:"column:device_last_seen_at"`
	OpenPairingCode bool       `json:"open_pairing_code" gorm:"column:open_pairing_code"`
}

// ---------------------------------------------------------------- audit --

type AuditFilter struct {
	TenantID    *uuid.UUID `query:"tenant_id"`
	AdminUserID *uuid.UUID `query:"admin_user_id"`
	Action      string     `query:"action" validate:"omitempty,max=60"`
}

type AuditEntry struct {
	ID          uuid.UUID   `json:"id" gorm:"column:id"`
	AdminUserID uuid.UUID   `json:"admin_user_id" gorm:"column:admin_user_id"`
	AdminEmail  *string     `json:"admin_email" gorm:"column:admin_email"`
	Action      string      `json:"action" gorm:"column:action"`
	TenantID    *uuid.UUID  `json:"tenant_id" gorm:"column:tenant_id"`
	TenantSlug  *string     `json:"tenant_slug" gorm:"column:tenant_slug"`
	TargetType  *string     `json:"target_type" gorm:"column:target_type"`
	TargetID    *uuid.UUID  `json:"target_id" gorm:"column:target_id"`
	Details     pgtype.JSON `json:"details" gorm:"column:details"`
	RequestID   *string     `json:"request_id" gorm:"column:request_id"`
	ClientIP    *string     `json:"client_ip" gorm:"column:client_ip"`
	CreatedAt   time.Time   `json:"created_at" gorm:"column:created_at"`
}

// Overview is the console landing page.
type Overview struct {
	Tenants        map[string]int `json:"tenants"`
	ActiveSupport  int            `json:"active_support_sessions"`
	Terminals      int            `json:"terminals"`
	PairedDevices  int            `json:"paired_devices"`
	DevicesSeen24h int            `json:"devices_seen_24h"`

	Subscriptions map[string]int    `json:"subscriptions"` // by status
	ByPlan        []PlanCount       `json:"by_plan"`       // live subscriptions
	NewThisMonth  int               `json:"new_tenants_this_month"`
	MRR           []MoneyByCurrency `json:"mrr"`              // active subscriptions, monthly-normalised
	Paid30d       []MoneyByCurrency `json:"payments_30d"`     // recorded payments
	Sales30d      []MoneyByCurrency `json:"tenant_sales_30d"` // completed sales across tenants
	TrialsEnding  []TenantBrief     `json:"trials_ending_7d"`
	RenewalsDue   []TenantBrief     `json:"renewals_due_7d"`
	PastDue       []TenantBrief     `json:"past_due"`
}
