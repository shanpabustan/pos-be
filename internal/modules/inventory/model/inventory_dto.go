package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type BalanceFilter struct {
	LocationID *uuid.UUID `query:"location_id"`
	VariantID  *uuid.UUID `query:"variant_id"`
	NonZero    bool       `query:"non_zero"`
}

type MovementFilter struct {
	LocationID   *uuid.UUID `query:"location_id"`
	VariantID    *uuid.UUID `query:"variant_id"`
	MovementType string     `query:"movement_type" validate:"omitempty,max=30"`
	From         string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To           string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
}

type CreateReasonCodeRequest struct {
	Code          string  `json:"code" validate:"required,max=30"`
	Name          string  `json:"name" validate:"required,max=100"`
	Direction     string  `json:"direction" validate:"required,oneof=in out both"`
	GLAccountHint *string `json:"gl_account_hint" validate:"omitempty,max=50"`
}

type LotFilter struct {
	VariantID uuid.UUID `query:"variant_id" validate:"required"`
}

type CreateLotRequest struct {
	VariantID      uuid.UUID        `json:"variant_id" validate:"required"`
	LotNo          string           `json:"lot_no" validate:"required,max=64"`
	ExpiryDate     *string          `json:"expiry_date" validate:"omitempty,datetime=2006-01-02"`
	ManufacturedOn *string          `json:"manufactured_on" validate:"omitempty,datetime=2006-01-02"`
	UnitCost       *decimal.Decimal `json:"unit_cost"`
	CurrencyCode   *string          `json:"currency_code" validate:"omitempty,len=3,uppercase"`
}

type SetLotStatusRequest struct {
	Version int    `json:"version" validate:"required,min=1"`
	Status  string `json:"status" validate:"required,oneof=active quarantine expired recalled"`
}

type SerialFilter struct {
	VariantID  uuid.UUID  `query:"variant_id" validate:"required"`
	Status     string     `query:"status" validate:"omitempty,oneof=registered in_stock reserved sold returned scrapped in_transit"`
	LocationID *uuid.UUID `query:"location_id"`
}

type RegisterSerialsRequest struct {
	VariantID uuid.UUID  `json:"variant_id" validate:"required"`
	LotID     *uuid.UUID `json:"lot_id"`
	SerialNos []string   `json:"serial_nos" validate:"required,min=1,max=1000,dive,required,max=100"`
}

// ------------------------------------------------------------- documents --

type DocFilter struct {
	LocationID *uuid.UUID `query:"location_id"`
	Status     string     `query:"status" validate:"omitempty,max=30"`
}

type AdjustmentLineInput struct {
	VariantID    uuid.UUID        `json:"variant_id" validate:"required"`
	LotID        *uuid.UUID       `json:"lot_id"`
	SerialID     *uuid.UUID       `json:"serial_id"`
	Qty          decimal.Decimal  `json:"qty"` // signed: + found / - lost
	UnitCost     *decimal.Decimal `json:"unit_cost"`
	ReasonCodeID *uuid.UUID       `json:"reason_code_id"`
	Notes        *string          `json:"notes" validate:"omitempty,max=500"`
}

type CreateAdjustmentRequest struct {
	LocationID   uuid.UUID             `json:"location_id" validate:"required"`
	ReasonCodeID *uuid.UUID            `json:"reason_code_id"`
	Notes        *string               `json:"notes" validate:"omitempty,max=1000"`
	Post         bool                  `json:"post"` // create and post in one call
	Lines        []AdjustmentLineInput `json:"lines" validate:"required,min=1,max=1000,dive"`
}

type ReverseRequest struct {
	Reason string `json:"reason" validate:"required,max=500"`
}

type TransferLineInput struct {
	VariantID    uuid.UUID       `json:"variant_id" validate:"required"`
	LotID        *uuid.UUID      `json:"lot_id"`
	SerialID     *uuid.UUID      `json:"serial_id"`
	QtyRequested decimal.Decimal `json:"qty_requested" validate:"dgt0"`
}

type CreateTransferRequest struct {
	SourceLocationID uuid.UUID           `json:"source_location_id" validate:"required"`
	DestLocationID   uuid.UUID           `json:"dest_location_id" validate:"required"`
	ExpectedAt       *time.Time          `json:"expected_at"`
	Notes            *string             `json:"notes" validate:"omitempty,max=1000"`
	Lines            []TransferLineInput `json:"lines" validate:"required,min=1,max=1000,dive"`
}

// LineQty is a per-line quantity for ship/receive (omitted lines: defaults).
type LineQty struct {
	LineID uuid.UUID       `json:"line_id" validate:"required"`
	Qty    decimal.Decimal `json:"qty" validate:"dgte0"`
}

type ShipRequest struct {
	Lines []LineQty `json:"lines" validate:"omitempty,dive"`
}

type ReceiveRequest struct {
	Lines []LineQty `json:"lines" validate:"omitempty,dive"` // omitted => receive everything in transit
	Close bool      `json:"close"`                           // write off what is still missing
}

type CreateCountRequest struct {
	LocationID uuid.UUID   `json:"location_id" validate:"required"`
	CountType  string      `json:"count_type" validate:"required,oneof=full cycle spot"`
	CategoryID *uuid.UUID  `json:"category_id"`
	Notes      *string     `json:"notes" validate:"omitempty,max=1000"`
	VariantIDs []uuid.UUID `json:"variant_ids" validate:"required_if=CountType spot,max=5000"` // spot counts
}

type CountEntry struct {
	LineID     *uuid.UUID      `json:"line_id"`
	VariantID  *uuid.UUID      `json:"variant_id" validate:"required_without=LineID"`
	LotID      *uuid.UUID      `json:"lot_id"`
	CountedQty decimal.Decimal `json:"counted_qty" validate:"dgte0"`
	Notes      *string         `json:"notes" validate:"omitempty,max=500"`
}

type EnterCountsRequest struct {
	Entries []CountEntry `json:"entries" validate:"required,min=1,max=5000,dive"`
}

type ReserveRequest struct {
	LocationID    uuid.UUID       `json:"location_id" validate:"required"`
	VariantID     uuid.UUID       `json:"variant_id" validate:"required"`
	Qty           decimal.Decimal `json:"qty" validate:"dgt0"`
	ExpiresAt     *time.Time      `json:"expires_at"`
	SourceDocType *string         `json:"source_doc_type" validate:"omitempty,max=50"`
	SourceDocID   *uuid.UUID      `json:"source_doc_id"`
}

type ReleaseRequest struct {
	Status string `json:"status" validate:"omitempty,oneof=released consumed"`
}

type ReservationFilter struct {
	LocationID    *uuid.UUID `query:"location_id"`
	Status        string     `query:"status" validate:"omitempty,oneof=active released consumed expired"`
	SourceDocType string     `query:"source_doc_type" validate:"omitempty,max=50"`
	SourceDocID   *uuid.UUID `query:"source_doc_id"`
}

type UpsertRuleRequest struct {
	OrgUnitID           uuid.UUID        `json:"org_unit_id" validate:"required"`
	VariantID           uuid.UUID        `json:"variant_id" validate:"required"`
	MinQty              *decimal.Decimal `json:"min_qty"`
	MaxQty              *decimal.Decimal `json:"max_qty"`
	ReorderPoint        *decimal.Decimal `json:"reorder_point"`
	ReorderQty          *decimal.Decimal `json:"reorder_qty"`
	SafetyStock         *decimal.Decimal `json:"safety_stock"`
	ReviewCycleDays     *int             `json:"review_cycle_days" validate:"omitempty,min=1"`
	LeadTimeDays        *int             `json:"lead_time_days" validate:"omitempty,min=0"`
	PreferredSupplierID *uuid.UUID       `json:"preferred_supplier_id"`
	SourceLocationID    *uuid.UUID       `json:"source_location_id"`
	IsActive            *bool            `json:"is_active"`
}

type RuleFilter struct {
	OrgUnitID *uuid.UUID `query:"org_unit_id"`
	VariantID *uuid.UUID `query:"variant_id"`
}

type LocationQuery struct {
	LocationID uuid.UUID `query:"location_id" validate:"required"`
}

type ExpiringQuery struct {
	LocationID *uuid.UUID `query:"location_id"`
	Days       int        `query:"days" validate:"omitempty,min=0,max=3650"`
}
