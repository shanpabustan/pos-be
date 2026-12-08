// Package model: reporting rows (pre-aggregated by reporting.refresh_daily).
package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// SalesRow is one group of the daily sales summary; the group columns that
// were not requested are empty.
type SalesRow struct {
	BusinessDate   *time.Time      `json:"business_date,omitempty" gorm:"column:business_date"`
	LocationID     *uuid.UUID      `json:"location_id,omitempty" gorm:"column:location_id"`
	VariantID      *uuid.UUID      `json:"variant_id,omitempty" gorm:"column:variant_id"`
	SKU            *string         `json:"sku,omitempty" gorm:"column:sku"`
	Name           *string         `json:"name,omitempty" gorm:"column:name"`
	Qty            decimal.Decimal `json:"qty" gorm:"column:qty"`
	Gross          decimal.Decimal `json:"gross" gorm:"column:gross"`
	DiscountTotal  decimal.Decimal `json:"discount_total" gorm:"column:discount_total"`
	Net            decimal.Decimal `json:"net" gorm:"column:net"`
	TaxTotal       decimal.Decimal `json:"tax_total" gorm:"column:tax_total"`
	LineTotal      decimal.Decimal `json:"line_total" gorm:"column:line_total"`
	CostTotal      decimal.Decimal `json:"cost_total" gorm:"column:cost_total"`
	Margin         decimal.Decimal `json:"margin" gorm:"column:margin"`
	ReturnedQty    decimal.Decimal `json:"returned_qty" gorm:"column:returned_qty"`
	ReturnedAmount decimal.Decimal `json:"returned_amount" gorm:"column:returned_amount"`
}

type TenderRow struct {
	BusinessDate time.Time       `json:"business_date" gorm:"column:business_date"`
	LocationID   uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	TenderTypeID uuid.UUID       `json:"tender_type_id" gorm:"column:tender_type_id"`
	TenderCode   string          `json:"tender_code" gorm:"column:tender_code"`
	CurrencyCode string          `json:"currency_code" gorm:"column:currency_code"`
	PaymentCount int             `json:"payment_count" gorm:"column:payment_count"`
	Amount       decimal.Decimal `json:"amount" gorm:"column:amount"`
	AmountLocal  decimal.Decimal `json:"amount_local" gorm:"column:amount_local"`
}

type StockRow struct {
	SnapshotDate time.Time       `json:"snapshot_date" gorm:"column:snapshot_date"`
	LocationID   uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	VariantID    uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	SKU          string          `json:"sku" gorm:"column:sku"`
	OnHand       decimal.Decimal `json:"on_hand" gorm:"column:on_hand"`
	Reserved     decimal.Decimal `json:"reserved" gorm:"column:reserved"`
	OnOrder      decimal.Decimal `json:"on_order" gorm:"column:on_order"`
	StockValue   decimal.Decimal `json:"stock_value" gorm:"column:stock_value"`
}

type SalesQuery struct {
	From       string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To         string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
	LocationID *uuid.UUID `query:"location_id"`
	// group_by: day | location | variant | day_location (default day)
	GroupBy string `query:"group_by" validate:"omitempty,oneof=day location variant day_location"`
}

type StockQuery struct {
	Date       string     `query:"date" validate:"omitempty,datetime=2006-01-02"`
	LocationID *uuid.UUID `query:"location_id"`
}

type RefreshRequest struct {
	From string `json:"from" validate:"required,datetime=2006-01-02"`
	To   string `json:"to" validate:"required,datetime=2006-01-02"`
}

type RefreshResult struct {
	SalesRows int `json:"sales_rows"`
	StockRows int `json:"stock_rows"`
}
