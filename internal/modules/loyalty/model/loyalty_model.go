// Package model: loyalty programs, accounts and the points ledger.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Program struct {
	ID           uuid.UUID   `json:"id" gorm:"column:id"`
	Code         string      `json:"code" gorm:"column:code"`
	Name         string      `json:"name" gorm:"column:name"`
	CurrencyCode string      `json:"currency_code" gorm:"column:currency_code"`
	EarnRules    pgtype.JSON `json:"earn_rules" gorm:"column:earn_rules"`
	BurnRules    pgtype.JSON `json:"burn_rules" gorm:"column:burn_rules"`
	ExpiryMonths *int        `json:"expiry_months" gorm:"column:expiry_months"`
	AutoEnroll   bool        `json:"auto_enroll" gorm:"column:auto_enroll"`
	IsDefault    bool        `json:"is_default" gorm:"column:is_default"`
	Status       string      `json:"status" gorm:"column:status"`
	Version      int         `json:"version" gorm:"column:version"`
}

type Account struct {
	ID             uuid.UUID       `json:"id" gorm:"column:id"`
	ProgramID      uuid.UUID       `json:"program_id" gorm:"column:program_id"`
	CustomerID     uuid.UUID       `json:"customer_id" gorm:"column:customer_id"`
	PointsBalance  decimal.Decimal `json:"points_balance" gorm:"column:points_balance"`
	LifetimeEarned decimal.Decimal `json:"lifetime_earned" gorm:"column:lifetime_earned"`
	Status         string          `json:"status" gorm:"column:status"`
	EnrolledAt     time.Time       `json:"enrolled_at" gorm:"column:enrolled_at"`
	Ledger         []Entry         `json:"ledger,omitempty" gorm:"-"`
}

type Entry struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	EntryType     string          `json:"entry_type" gorm:"column:entry_type"`
	Points        decimal.Decimal `json:"points" gorm:"column:points"`
	BusinessDate  time.Time       `json:"business_date" gorm:"column:business_date"`
	ExpiresAt     *time.Time      `json:"expires_at" gorm:"column:expires_at"`
	SourceDocType *string         `json:"source_doc_type" gorm:"column:source_doc_type"`
	SourceDocID   *uuid.UUID      `json:"source_doc_id" gorm:"column:source_doc_id"`
	Notes         *string         `json:"notes" gorm:"column:notes"`
	CreatedAt     time.Time       `json:"created_at" gorm:"column:created_at"`
}

type CreateProgramRequest struct {
	Code         string      `json:"code" validate:"required,max=30"`
	Name         string      `json:"name" validate:"required,max=100"`
	CurrencyCode string      `json:"currency_code" validate:"required,len=3,uppercase"`
	EarnRules    pgtype.JSON `json:"earn_rules"`
	BurnRules    pgtype.JSON `json:"burn_rules"`
	ExpiryMonths *int        `json:"expiry_months" validate:"omitempty,min=1"`
	AutoEnroll   *bool       `json:"auto_enroll"`
	IsDefault    bool        `json:"is_default"`
}

type AccountFilter struct {
	CustomerID *uuid.UUID `query:"customer_id"`
	ProgramID  *uuid.UUID `query:"program_id"`
}

type EnrollRequest struct {
	CustomerID uuid.UUID `json:"customer_id" validate:"required"`
}

type AdjustRequest struct {
	Points decimal.Decimal `json:"points"` // signed
	Notes  string          `json:"notes" validate:"required,max=300"`
}

type ExpireResult struct {
	AccountsExpired int `json:"accounts_expired"`
}
