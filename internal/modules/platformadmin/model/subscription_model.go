package model

import (
	"encoding/json"
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ---------------------------------------------------------------- plans --

type UpdatePlanRequest struct {
	Version         int              `json:"version" validate:"required,min=1"`
	Name            *string          `json:"name,omitempty" validate:"omitempty,max=120"`
	Description     *string          `json:"description,omitempty" validate:"omitempty,max=500"`
	Price           *decimal.Decimal `json:"price,omitempty" validate:"omitempty,dgte0"`
	CurrencyCode    *string          `json:"currency_code,omitempty" validate:"omitempty,len=3"`
	BillingPeriod   *string          `json:"billing_period,omitempty" validate:"omitempty,oneof=monthly yearly"`
	TrialDays       *int             `json:"trial_days,omitempty" validate:"omitempty,min=0,max=365"`
	GraceDays       *int             `json:"grace_days,omitempty" validate:"omitempty,min=0,max=90"`
	Limits          map[string]any   `json:"limits,omitempty"`
	IncludedModules []string         `json:"included_modules,omitempty" validate:"omitempty,max=20,dive,max=40"`
	IsActive        *bool            `json:"is_active,omitempty"`
}

// ------------------------------------------------------- subscriptions --

type Subscription struct {
	ID                uuid.UUID        `json:"id" gorm:"column:id"`
	TenantID          uuid.UUID        `json:"tenant_id" gorm:"column:tenant_id"`
	TenantSlug        string           `json:"tenant_slug,omitempty" gorm:"column:tenant_slug"`
	TenantName        string           `json:"tenant_name,omitempty" gorm:"column:tenant_name"`
	TenantStatus      string           `json:"tenant_status,omitempty" gorm:"column:tenant_status"`
	PlanID            uuid.UUID        `json:"plan_id" gorm:"column:plan_id"`
	PlanCode          string           `json:"plan_code" gorm:"column:plan_code"`
	PlanName          string           `json:"plan_name" gorm:"column:plan_name"`
	Status            string           `json:"status" gorm:"column:status"`
	PeriodStart       time.Time        `json:"current_period_start" gorm:"column:current_period_start"`
	PeriodEnd         time.Time        `json:"current_period_end" gorm:"column:current_period_end"`
	GraceEndsAt       *time.Time       `json:"grace_ends_at" gorm:"column:grace_ends_at"`
	Price             *decimal.Decimal `json:"price" gorm:"column:price"`
	CurrencyCode      *string          `json:"currency_code" gorm:"column:currency_code"`
	BillingPeriod     *string          `json:"billing_period" gorm:"column:billing_period"`
	AddonModules      pgtype.TextArray `json:"addon_modules" gorm:"column:addon_modules"`
	LimitOverrides    pgtype.JSON      `json:"limit_overrides" gorm:"column:limit_overrides"`
	CancelAtPeriodEnd bool             `json:"cancel_at_period_end" gorm:"column:cancel_at_period_end"`
	CancelledAt       *time.Time       `json:"cancelled_at" gorm:"column:cancelled_at"`
	CancelReason      *string          `json:"cancel_reason" gorm:"column:cancel_reason"`
	Notes             *string          `json:"notes" gorm:"column:notes"`
	CreatedAt         time.Time        `json:"created_at" gorm:"column:created_at"`
}

type SubscriptionFilter struct {
	Status           string `query:"status" validate:"omitempty,oneof=trialing active past_due cancelled expired live"`
	PlanCode         string `query:"plan_code" validate:"omitempty,max=40"`
	EndingWithinDays int    `query:"ending_within_days" validate:"omitempty,min=1,max=365"`
}

type SubscriptionEvent struct {
	ID             uuid.UUID   `json:"id" gorm:"column:id"`
	SubscriptionID *uuid.UUID  `json:"subscription_id" gorm:"column:subscription_id"`
	Event          string      `json:"event" gorm:"column:event"`
	FromStatus     *string     `json:"from_status" gorm:"column:from_status"`
	ToStatus       *string     `json:"to_status" gorm:"column:to_status"`
	Details        pgtype.JSON `json:"details" gorm:"column:details"`
	ActorUserID    *uuid.UUID  `json:"actor_user_id" gorm:"column:actor_user_id"`
	ActorEmail     *string     `json:"actor_email" gorm:"column:actor_email"`
	CreatedAt      time.Time   `json:"created_at" gorm:"column:created_at"`
}

type Payment struct {
	ID             uuid.UUID       `json:"id" gorm:"column:id"`
	SubscriptionID uuid.UUID       `json:"subscription_id" gorm:"column:subscription_id"`
	Amount         decimal.Decimal `json:"amount" gorm:"column:amount"`
	CurrencyCode   string          `json:"currency_code" gorm:"column:currency_code"`
	Periods        int             `json:"periods" gorm:"column:periods"`
	PeriodStart    time.Time       `json:"period_start" gorm:"column:period_start"`
	PeriodEnd      time.Time       `json:"period_end" gorm:"column:period_end"`
	Method         string          `json:"method" gorm:"column:method"`
	Reference      *string         `json:"reference" gorm:"column:reference"`
	PaidAt         time.Time       `json:"paid_at" gorm:"column:paid_at"`
	RecordedBy     *uuid.UUID      `json:"recorded_by" gorm:"column:recorded_by"`
	RecordedEmail  *string         `json:"recorded_by_email" gorm:"column:recorded_by_email"`
	Notes          *string         `json:"notes" gorm:"column:notes"`
}

// SubscriptionDetail is the "Subscription" tab of a tenant in the console.
type SubscriptionDetail struct {
	Current  *Subscription       `json:"current"`
	History  []Subscription      `json:"history"`
	Events   []SubscriptionEvent `json:"events"`
	Payments []Payment           `json:"payments"`
}

type ExtendRequest struct {
	Until  time.Time `json:"until" validate:"required"`
	Reason string    `json:"reason" validate:"required,min=3,max=300"`
}

type CancelRequest struct {
	AtPeriodEnd bool   `json:"at_period_end"`
	Reason      string `json:"reason" validate:"required,min=3,max=300"`
}

type ReactivateRequest struct {
	PeriodEnd *time.Time `json:"current_period_end,omitempty"`
}

type PaymentRequest struct {
	Amount       decimal.Decimal `json:"amount" validate:"dgt0"`
	CurrencyCode string          `json:"currency_code,omitempty" validate:"omitempty,len=3"`
	Periods      int             `json:"periods,omitempty" validate:"omitempty,min=1,max=36"`
	Method       string          `json:"method,omitempty" validate:"omitempty,oneof=bank_transfer card ewallet cash check other"`
	Reference    string          `json:"reference,omitempty" validate:"omitempty,max=100"`
	PaidAt       *time.Time      `json:"paid_at,omitempty"`
	Notes        string          `json:"notes,omitempty" validate:"omitempty,max=500"`
}

// LimitsRequest sets the per-tenant deal on the live subscription. A limit
// sent as null removes that override (the plan's value applies again).
type LimitsRequest struct {
	LimitOverrides map[string]*int `json:"limit_overrides,omitempty"`
	AddonModules   *[]string       `json:"addon_modules,omitempty" validate:"omitempty,max=20,dive,max=40"`
	Notes          *string         `json:"notes,omitempty" validate:"omitempty,max=500"`
}

// ---------------------------------------------------------------- usage --

type Usage struct {
	TenantID uuid.UUID         `json:"tenant_id"`
	Limited  bool              `json:"limited"` // false: no live subscription, nothing is limited
	Limits   map[string]*int64 `json:"limits"`  // effective (plan + overrides); null = unlimited
	Used     map[string]int64  `json:"used"`
	// OverLimit lists limits that are exceeded (max_staff is soft; the others
	// can only be exceeded when a plan was downgraded).
	OverLimit []string `json:"over_limit"`
	Modules   struct {
		Enabled     []string `json:"enabled"`
		Allowed     []string `json:"allowed"` // null = not limited
		OutsidePlan []string `json:"outside_plan"`
	} `json:"modules"`
	Sales            []SalesTotal `json:"sales"`
	LastSaleAt       *time.Time   `json:"last_sale_at"`
	LastDeviceSeenAt *time.Time   `json:"last_device_seen_at"`
}

type UsageRow struct {
	Limits        pgtype.JSON      `gorm:"column:limits"`
	Locations     int64            `gorm:"column:locations"`
	Terminals     int64            `gorm:"column:terminals"`
	Staff         int64            `gorm:"column:staff"`
	PairedDevices int64            `gorm:"column:paired_devices"`
	Products      int64            `gorm:"column:products"`
	Enabled       pgtype.TextArray `gorm:"column:enabled"`
	Allowed       pgtype.TextArray `gorm:"column:allowed"`
	HasAllowed    bool             `gorm:"column:has_allowed"`
	LastSaleAt    *time.Time       `gorm:"column:last_sale_at"`
	LastDeviceAt  *time.Time       `gorm:"column:last_device_seen_at"`
}

type SalesTotal struct {
	Window       string          `json:"window" gorm:"column:window"` // today | 30d
	CurrencyCode string          `json:"currency_code" gorm:"column:currency_code"`
	Count        int64           `json:"count" gorm:"column:count"`
	Total        decimal.Decimal `json:"total" gorm:"column:total"`
}

// ------------------------------------------------------------- settings --

// SettingDef describes a known tenant setting (console renders typed inputs).
type SettingDef struct {
	Key         string `json:"key"`
	Type        string `json:"type"` // bool | int
	Default     any    `json:"default"`
	Min         *int   `json:"min,omitempty"`
	Max         *int   `json:"max,omitempty"`
	Description string `json:"description"`
}

type TenantSetting struct {
	Key       string      `json:"key" gorm:"column:key"`
	Value     pgtype.JSON `json:"value" gorm:"column:value"`
	Known     bool        `json:"known" gorm:"-"`
	IsDefault bool        `json:"is_default" gorm:"-"`
	UpdatedAt *time.Time  `json:"updated_at" gorm:"column:updated_at"`
}

type PutSettingRequest struct {
	Value json.RawMessage `json:"value" validate:"required"`
}

// ------------------------------------------------------------- dashboard --

type TenantBrief struct {
	TenantID  uuid.UUID        `json:"tenant_id" gorm:"column:tenant_id"`
	Slug      string           `json:"slug" gorm:"column:slug"`
	Name      string           `json:"name" gorm:"column:name"`
	PlanCode  string           `json:"plan_code" gorm:"column:plan_code"`
	Status    string           `json:"subscription_status" gorm:"column:status"`
	PeriodEnd time.Time        `json:"current_period_end" gorm:"column:current_period_end"`
	Price     *decimal.Decimal `json:"price" gorm:"column:price"`
	Currency  *string          `json:"currency_code" gorm:"column:currency_code"`
	DaysToEnd int              `json:"days_to_end" gorm:"column:days_to_end"`
}

type PlanCount struct {
	PlanCode string `json:"plan_code" gorm:"column:plan_code"`
	PlanName string `json:"plan_name" gorm:"column:plan_name"`
	Tenants  int    `json:"tenants" gorm:"column:tenants"`
}

type MoneyByCurrency struct {
	CurrencyCode string          `json:"currency_code" gorm:"column:currency_code"`
	Amount       decimal.Decimal `json:"amount" gorm:"column:amount"`
	Count        int64           `json:"count,omitempty" gorm:"column:count"`
}
