// Package model: gift cards and store credit (stored value accounts).
package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Account struct {
	ID           uuid.UUID       `json:"id" gorm:"column:id"`
	AccountNo    string          `json:"account_no" gorm:"column:account_no"`
	Kind         string          `json:"kind" gorm:"column:kind"`
	CustomerID   *uuid.UUID      `json:"customer_id" gorm:"column:customer_id"`
	CurrencyCode string          `json:"currency_code" gorm:"column:currency_code"`
	Balance      decimal.Decimal `json:"balance" gorm:"column:balance"`
	Status       string          `json:"status" gorm:"column:status"`
	IssuedAt     time.Time       `json:"issued_at" gorm:"column:issued_at"`
	ExpiresAt    *time.Time      `json:"expires_at" gorm:"column:expires_at"`
	Version      int             `json:"version" gorm:"column:version"`
	Ledger       []Entry         `json:"ledger,omitempty" gorm:"-"`
}

type Entry struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	EntryType     string          `json:"entry_type" gorm:"column:entry_type"`
	Amount        decimal.Decimal `json:"amount" gorm:"column:amount"`
	BusinessDate  time.Time       `json:"business_date" gorm:"column:business_date"`
	SourceDocType *string         `json:"source_doc_type" gorm:"column:source_doc_type"`
	SourceDocID   *uuid.UUID      `json:"source_doc_id" gorm:"column:source_doc_id"`
	Notes         *string         `json:"notes" gorm:"column:notes"`
	CreatedAt     time.Time       `json:"created_at" gorm:"column:created_at"`
}

type IssueRequest struct {
	Kind         string          `json:"kind" validate:"required,oneof=gift_card store_credit"`
	CurrencyCode string          `json:"currency_code" validate:"required,len=3,uppercase"`
	Amount       decimal.Decimal `json:"amount" validate:"dgte0"`
	CustomerID   *uuid.UUID      `json:"customer_id"`
	AccountNo    *string         `json:"account_no" validate:"omitempty,max=40"`
	ExpiresAt    *time.Time      `json:"expires_at"`
}

type AccountFilter struct {
	AccountNo  string     `query:"account_no" validate:"omitempty,max=40"`
	CustomerID *uuid.UUID `query:"customer_id"`
	Kind       string     `query:"kind" validate:"omitempty,oneof=gift_card store_credit"`
}

type LoadRequest struct {
	Amount decimal.Decimal `json:"amount" validate:"dgt0"`
	Notes  *string         `json:"notes" validate:"omitempty,max=300"`
}

type AdjustRequest struct {
	Amount decimal.Decimal `json:"amount"` // signed
	Notes  string          `json:"notes" validate:"required,max=300"`
}

type StatusRequest struct {
	Version int    `json:"version" validate:"required,min=1"`
	Status  string `json:"status" validate:"required,oneof=active frozen closed"`
}
