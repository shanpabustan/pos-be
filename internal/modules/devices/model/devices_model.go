// Package model: POS device pairing, device identity and on-device login.
package model

import (
	"encoding/json"
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

// ---------------------------------------------------------------- pairing --

// PairingCode is shown once in the Back Office / console. The device types it
// (dashes and case are ignored).
type PairingCode struct {
	Code       string    `json:"code"`
	TerminalID uuid.UUID `json:"terminal_id"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type PairRequest struct {
	Code        string  `json:"code" validate:"required,min=8,max=12"`
	DeviceName  string  `json:"device_name" validate:"required,max=100"`
	Fingerprint *string `json:"fingerprint,omitempty" validate:"omitempty,max=200"`
	AppVersion  *string `json:"app_version,omitempty" validate:"omitempty,max=40"`
}

// PairResult carries the device key exactly once; the device stores it
// (Electron safeStorage) and sends it as X-Device-Key.
type PairResult struct {
	DeviceID  uuid.UUID     `json:"device_id"`
	DeviceKey string        `json:"device_key"`
	Context   DeviceContext `json:"context"`
}

// PairingRow is the code lookup (platform pool, before the tenant is known).
type PairingRow struct {
	TenantID       uuid.UUID  `gorm:"column:tenant_id"`
	CodeID         uuid.UUID  `gorm:"column:code_id"`
	TerminalID     uuid.UUID  `gorm:"column:terminal_id"`
	ExpiresAt      time.Time  `gorm:"column:expires_at"`
	UsedAt         *time.Time `gorm:"column:used_at"`
	CreatedBy      *uuid.UUID `gorm:"column:created_by"`
	TerminalStatus string     `gorm:"column:terminal_status"`
	TenantStatus   string     `gorm:"column:tenant_status"`
}

// ----------------------------------------------------------------- device --

// DeviceContext is everything a POS needs to boot: who it is and where.
type DeviceContext struct {
	TenantID       uuid.UUID `json:"tenant_id" gorm:"column:tenant_id"`
	TenantSlug     string    `json:"tenant_slug" gorm:"column:tenant_slug"`
	TenantName     string    `json:"tenant_name" gorm:"column:tenant_name"`
	TenantStatus   string    `json:"tenant_status" gorm:"column:tenant_status"`
	BaseCurrency   string    `json:"base_currency" gorm:"column:base_currency"`
	TerminalID     uuid.UUID `json:"terminal_id" gorm:"column:terminal_id"`
	TerminalCode   string    `json:"terminal_code" gorm:"column:terminal_code"`
	TerminalName   string    `json:"terminal_name" gorm:"column:terminal_name"`
	TerminalStatus string    `json:"terminal_status" gorm:"column:terminal_status"`
	TerminalType   string    `json:"terminal_type" gorm:"column:terminal_type"`
	LocationID     uuid.UUID `json:"location_id" gorm:"column:location_id"`
	LocationCode   string    `json:"location_code" gorm:"column:location_code"`
	LocationName   string    `json:"location_name" gorm:"column:location_name"`
	Timezone       string    `json:"timezone" gorm:"column:timezone"`
	CurrencyCode   string    `json:"currency_code" gorm:"column:currency_code"`
	ModulesCSV     string    `json:"-" gorm:"column:modules"`
	Modules        []string  `json:"modules" gorm:"-"`
}

// DeviceKeyRow is the X-Device-Key lookup.
type DeviceKeyRow struct {
	TenantID   uuid.UUID  `gorm:"column:tenant_id"`
	DeviceID   uuid.UUID  `gorm:"column:device_id"`
	TerminalID uuid.UUID  `gorm:"column:terminal_id"`
	KeyHash    string     `gorm:"column:key_hash"`
	RevokedAt  *time.Time `gorm:"column:revoked_at"`
}

// Device is a paired device as listed in the Back Office / console.
type Device struct {
	ID          uuid.UUID  `json:"id" gorm:"column:id"`
	TerminalID  uuid.UUID  `json:"terminal_id" gorm:"column:terminal_id"`
	Name        string     `json:"name" gorm:"column:name"`
	KeyPrefix   string     `json:"key_prefix" gorm:"column:key_prefix"`
	Fingerprint *string    `json:"fingerprint" gorm:"column:fingerprint"`
	AppVersion  *string    `json:"app_version" gorm:"column:app_version"`
	PairedAt    time.Time  `json:"paired_at" gorm:"column:paired_at"`
	LastSeenAt  *time.Time `json:"last_seen_at" gorm:"column:last_seen_at"`
	RevokedAt   *time.Time `json:"revoked_at" gorm:"column:revoked_at"`
}

// ------------------------------------------------------------ device login --

// DeviceLoginRequest: either email + password, or employee_code + pin.
type DeviceLoginRequest struct {
	Email        string `json:"email,omitempty" validate:"omitempty,email,max=254"`
	Password     string `json:"password,omitempty" validate:"omitempty,max=256"`
	EmployeeCode string `json:"employee_code,omitempty" validate:"omitempty,max=40"`
	PIN          string `json:"pin,omitempty" validate:"omitempty,numeric,min=4,max=8"`
}

// LoginMember is the membership a device login resolves to.
type LoginMember struct {
	MembershipID   uuid.UUID  `gorm:"column:membership_id"`
	UserID         uuid.UUID  `gorm:"column:user_id"`
	DisplayName    string     `gorm:"column:display_name"`
	PasswordHash   *string    `gorm:"column:password_hash"`
	PINHash        *string    `gorm:"column:pin_hash"`
	FailedAttempts int        `gorm:"column:failed_attempts"`
	LockedUntil    *time.Time `gorm:"column:locked_until"`
	CanAccess      bool       `gorm:"column:can_access"`
}

type SetPINRequest struct {
	PIN string `json:"pin" validate:"required,numeric,min=4,max=8"`
}

// DeviceSession is the token pair a cashier gets after signing in on a device.
// The access token works on every tenant route; send X-Terminal-ID too.
type DeviceSession struct {
	AccessToken  IssuedToken `json:"access_token"`
	RefreshToken IssuedToken `json:"refresh_token"`
	TenantID     uuid.UUID   `json:"tenant_id"`
	MembershipID uuid.UUID   `json:"membership_id"`
	UserID       uuid.UUID   `json:"user_id"`
	DisplayName  string      `json:"display_name"`
	TerminalID   uuid.UUID   `json:"terminal_id"`
}

type IssuedToken struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ------------------------------------------------------------- offline mode --

// OfflineRoster lets a paired POS sign staff in with their PIN while offline.
// pin_hash is argon2id in PHC format ($argon2id$v=19$m=..,t=..,p=..$salt$hash):
// verify it locally, keep the roster encrypted (safeStorage) and discard it
// after valid_until. Re-fetch on every online start and after PIN changes.
type OfflineRoster struct {
	TerminalID        uuid.UUID       `json:"terminal_id"`
	LocationID        uuid.UUID       `json:"location_id"`
	GeneratedAt       time.Time       `json:"generated_at"`
	ValidUntil        time.Time       `json:"valid_until"`
	OfflinePINEnabled bool            `json:"offline_pin_enabled"`
	MaxFailedAttempts int             `json:"max_failed_attempts"`
	Members           []OfflineMember `json:"members"`
}

type OfflineMember struct {
	MembershipID uuid.UUID        `json:"membership_id" gorm:"column:membership_id"`
	UserID       uuid.UUID        `json:"user_id" gorm:"column:user_id"`
	DisplayName  string           `json:"display_name" gorm:"column:display_name"`
	EmployeeCode string           `json:"employee_code" gorm:"column:employee_code"`
	PINHash      *string          `json:"pin_hash,omitempty" gorm:"column:pin_hash"`
	PINRotatedAt time.Time        `json:"pin_rotated_at" gorm:"column:pin_rotated_at"`
	LockedUntil  *time.Time       `json:"locked_until" gorm:"column:locked_until"`
	Permissions  pgtype.TextArray `json:"permissions" gorm:"column:permissions"` // held at this site
}

type OfflineSettings struct {
	MaxHours int  `gorm:"column:max_hours"`
	PINLogin bool `gorm:"column:pin_login"`
}

// DeviceSyncRequest uploads sales rung up offline. Each sale names the
// cashier who signed in with their PIN (cashier_membership_id); the device
// key, not a user token, authenticates the upload.
type DeviceSyncRequest struct {
	BatchID uuid.UUID         `json:"batch_id" validate:"required"`
	Sales   []json.RawMessage `json:"sales" validate:"required,min=1,max=1000"`
}

type SyncBatch struct {
	ID         uuid.UUID   `json:"id" gorm:"column:id"`
	TerminalID uuid.UUID   `json:"terminal_id" gorm:"column:terminal_id"`
	BatchID    uuid.UUID   `json:"batch_id" gorm:"column:batch_id"`
	ReceivedAt time.Time   `json:"received_at" gorm:"column:received_at"`
	ItemCount  int         `json:"item_count" gorm:"column:item_count"`
	Accepted   int         `json:"accepted" gorm:"column:accepted"`
	Duplicates int         `json:"duplicates" gorm:"column:duplicates"`
	Rejected   int         `json:"rejected" gorm:"column:rejected"`
	Errors     pgtype.JSON `json:"errors" gorm:"column:errors"`
	Results    pgtype.JSON `json:"results" gorm:"column:results"`
}
