package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// --------------------------------------------------------------- tenders --

type CreateTenderRequest struct {
	Code              string  `json:"code" validate:"required,max=30"`
	Name              string  `json:"name" validate:"required,max=100"`
	Kind              string  `json:"kind" validate:"required,oneof=cash card ewallet bank_transfer gift_card store_credit voucher loyalty_points on_account"`
	CurrencyCode      *string `json:"currency_code" validate:"omitempty,len=3,uppercase"`
	RequiresReference bool    `json:"requires_reference"`
	OpensDrawer       bool    `json:"opens_drawer"`
	AllowsChange      bool    `json:"allows_change"`
	IsForeignCurrency bool    `json:"is_foreign_currency"`
	SortOrder         int     `json:"sort_order"`
}

type SetLocationTenderRequest struct {
	OrgUnitID    uuid.UUID `json:"org_unit_id" validate:"required"`
	TenderTypeID uuid.UUID `json:"tender_type_id" validate:"required"`
	IsEnabled    bool      `json:"is_enabled"`
	SortOrder    *int      `json:"sort_order"`
}

// ---------------------------------------------------------- cash sessions --

type OpenSessionRequest struct {
	TerminalID   uuid.UUID       `json:"terminal_id" validate:"required"`
	OpeningFloat decimal.Decimal `json:"opening_float" validate:"dgte0"`
	Notes        *string         `json:"notes" validate:"omitempty,max=500"`
}

type CashOperationRequest struct {
	Type         string          `json:"type" validate:"required,oneof=pay_in pay_out drop"`
	Amount       decimal.Decimal `json:"amount" validate:"dgt0"`
	Reason       string          `json:"reason" validate:"required,max=300"`
	CurrencyCode *string         `json:"currency_code" validate:"omitempty,len=3,uppercase"`
}

type CurrencyCount struct {
	CurrencyCode  string          `json:"currency_code" validate:"required,len=3,uppercase"`
	Denominations map[string]int  `json:"denominations"`
	Total         decimal.Decimal `json:"total" validate:"dgte0"`
}

type CloseSessionRequest struct {
	CountedCash decimal.Decimal `json:"counted_cash" validate:"dgte0"`
	Counts      []CurrencyCount `json:"counts" validate:"omitempty,dive"`
	Notes       *string         `json:"notes" validate:"omitempty,max=500"`
}

type SessionFilter struct {
	TerminalID *uuid.UUID `query:"terminal_id"`
	LocationID *uuid.UUID `query:"location_id"`
	Status     string     `query:"status" validate:"omitempty,oneof=open closed reconciled"`
}

// ------------------------------------------------------------ post a sale --
// The shapes mirror the sales.post_sale payload; optional keys are omitted
// (not null) so the database sees them as absent.

type DiscountInput struct {
	DiscountTypeID *uuid.UUID       `json:"discount_type_id,omitempty"`
	PromotionID    *uuid.UUID       `json:"promotion_id,omitempty"`
	CouponID       *uuid.UUID       `json:"coupon_id,omitempty"`
	Value          *decimal.Decimal `json:"value,omitempty"`
	Amount         *decimal.Decimal `json:"amount,omitempty"` // promotions: computed by the POS
	ApprovedBy     *uuid.UUID       `json:"approved_by,omitempty"`
	Captured       map[string]any   `json:"captured,omitempty"`
}

type ModifierInput struct {
	ModifierOptionID uuid.UUID        `json:"modifier_option_id" validate:"required"`
	Qty              *decimal.Decimal `json:"qty,omitempty"`
}

type SaleLineInput struct {
	ID        *uuid.UUID       `json:"id,omitempty"`
	VariantID uuid.UUID        `json:"variant_id" validate:"required"`
	UomID     *uuid.UUID       `json:"uom_id,omitempty"`
	Qty       decimal.Decimal  `json:"qty" validate:"dgt0"`
	UnitPrice *decimal.Decimal `json:"unit_price,omitempty"`
	LotID     *uuid.UUID       `json:"lot_id,omitempty"`
	SerialID  *uuid.UUID       `json:"serial_id,omitempty"`
	Discounts []DiscountInput  `json:"discounts,omitempty" validate:"omitempty,max=10,dive"`
	Modifiers []ModifierInput  `json:"modifiers,omitempty" validate:"omitempty,max=30,dive"`
}

type PaymentInput struct {
	TenderTypeID         uuid.UUID       `json:"tender_type_id" validate:"required"`
	Amount               decimal.Decimal `json:"amount" validate:"dgt0"`
	CurrencyCode         *string         `json:"currency_code,omitempty" validate:"omitempty,len=3,uppercase"`
	Reference            *string         `json:"reference,omitempty" validate:"omitempty,max=100"`
	CardLast4            *string         `json:"card_last4,omitempty" validate:"omitempty,len=4,numeric"`
	AuthCode             *string         `json:"auth_code,omitempty" validate:"omitempty,max=50"`
	StoredValueAccountID *uuid.UUID      `json:"stored_value_account_id,omitempty"`
}

type PostSaleRequest struct {
	ClientTxnID         uuid.UUID       `json:"client_txn_id" validate:"required"`
	ID                  *uuid.UUID      `json:"id,omitempty"`
	TerminalID          *uuid.UUID      `json:"terminal_id,omitempty"`
	LocationID          *uuid.UUID      `json:"location_id,omitempty" validate:"required_without=TerminalID"`
	CashSessionID       *uuid.UUID      `json:"cash_session_id,omitempty"`
	CustomerID          *uuid.UUID      `json:"customer_id,omitempty"`
	Channel             string          `json:"channel,omitempty" validate:"omitempty,oneof=pos ecommerce marketplace delivery b2b"`
	DocType             string          `json:"doc_type,omitempty" validate:"omitempty,oneof=sales_invoice receipt order"`
	DocNo               *string         `json:"doc_no,omitempty" validate:"omitempty,max=40"`
	IsOffline           bool            `json:"is_offline,omitempty"`
	CapturedAt          *time.Time      `json:"captured_at,omitempty"`
	BusinessDate        *string         `json:"business_date,omitempty" validate:"omitempty,datetime=2006-01-02"`
	CurrencyCode        *string         `json:"currency_code,omitempty" validate:"omitempty,len=3,uppercase"`
	Notes               *string         `json:"notes,omitempty" validate:"omitempty,max=500"`
	Lines               []SaleLineInput `json:"lines" validate:"required,min=1,max=500,dive"`
	Payments            []PaymentInput  `json:"payments" validate:"omitempty,max=20,dive"`
	CashierMembershipID *uuid.UUID      `json:"cashier_membership_id,omitempty"` // set by the server
}

type SaleResult struct {
	SaleID       uuid.UUID        `json:"sale_id"`
	BusinessDate string           `json:"business_date"`
	DocNo        *string          `json:"doc_no"`
	Duplicate    bool             `json:"duplicate"`
	Total        *decimal.Decimal `json:"total,omitempty"`
	Change       *decimal.Decimal `json:"change,omitempty"`
	Warnings     json.RawMessage  `json:"warnings,omitempty"`
}

type VoidRequest struct {
	Reason string `json:"reason" validate:"required,max=300"`
}

type SaleFilter struct {
	LocationID *uuid.UUID `query:"location_id"`
	TerminalID *uuid.UUID `query:"terminal_id"`
	CustomerID *uuid.UUID `query:"customer_id"`
	Status     string     `query:"status" validate:"omitempty,oneof=completed voided"`
	From       string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To         string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
	DocNo      string     `query:"doc_no" validate:"omitempty,max=40"`
}

// ----------------------------------------------------------------- returns --

type ReturnLineInput struct {
	OriginalLineID uuid.UUID       `json:"original_line_id" validate:"required"`
	Qty            decimal.Decimal `json:"qty" validate:"dgt0"`
	Restock        *bool           `json:"restock,omitempty"`
}

type RefundInput struct {
	TenderTypeID         uuid.UUID       `json:"tender_type_id" validate:"required"`
	Amount               decimal.Decimal `json:"amount" validate:"dgt0"`
	CurrencyCode         *string         `json:"currency_code,omitempty" validate:"omitempty,len=3,uppercase"`
	Reference            *string         `json:"reference,omitempty" validate:"omitempty,max=100"`
	StoredValueAccountID *uuid.UUID      `json:"stored_value_account_id,omitempty"`
}

type PostReturnRequest struct {
	ClientTxnID          uuid.UUID         `json:"client_txn_id" validate:"required"`
	OriginalSaleID       uuid.UUID         `json:"original_sale_id" validate:"required"`
	OriginalBusinessDate string            `json:"original_business_date,omitempty" validate:"omitempty,datetime=2006-01-02"`
	TerminalID           *uuid.UUID        `json:"terminal_id,omitempty"`
	CashSessionID        *uuid.UUID        `json:"cash_session_id,omitempty"`
	Reason               string            `json:"reason" validate:"required,max=300"`
	Lines                []ReturnLineInput `json:"lines" validate:"required,min=1,max=500,dive"`
	Refunds              []RefundInput     `json:"refunds" validate:"required,min=1,max=10,dive"`
}

type ReturnResult struct {
	ReturnID     uuid.UUID        `json:"return_id"`
	DocNo        *string          `json:"doc_no"`
	BusinessDate *string          `json:"business_date"`
	RefundTotal  *decimal.Decimal `json:"refund_total"`
	Duplicate    bool             `json:"duplicate"`
}

// -------------------------------------------------------------- sync / fiscal --

type SyncRequest struct {
	TerminalID uuid.UUID         `json:"terminal_id" validate:"required"`
	BatchID    uuid.UUID         `json:"batch_id" validate:"required"`
	Sales      []json.RawMessage `json:"sales" validate:"required,max=1000"`
}

type ZReadingRequest struct {
	BusinessDate string `json:"business_date" validate:"required,datetime=2006-01-02"`
}

type ReadingFilter struct {
	TerminalID  *uuid.UUID `query:"terminal_id"`
	ReadingType string     `query:"reading_type" validate:"omitempty,oneof=x z"`
	From        string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To          string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
}
