// Package model: inventory entities. Quantities are signed in the ledger and
// expressed in the variant's base UoM.
package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Balance struct {
	LocationID     uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	VariantID      uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	SKU            string          `json:"sku" gorm:"column:sku"`
	Name           string          `json:"name" gorm:"column:name"`
	LotID          *uuid.UUID      `json:"lot_id" gorm:"column:lot_id"`
	LotNo          *string         `json:"lot_no" gorm:"column:lot_no"`
	ExpiryDate     *time.Time      `json:"expiry_date" gorm:"column:expiry_date"`
	OnHand         decimal.Decimal `json:"on_hand" gorm:"column:on_hand"`
	Reserved       decimal.Decimal `json:"reserved" gorm:"column:reserved"`
	Available      decimal.Decimal `json:"available" gorm:"column:available"`
	OnOrder        decimal.Decimal `json:"on_order" gorm:"column:on_order"`
	AvgCost        decimal.Decimal `json:"avg_cost" gorm:"column:avg_cost"`
	LastMovementAt *time.Time      `json:"last_movement_at" gorm:"column:last_movement_at"`
}

type Movement struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	BusinessDate  time.Time       `json:"business_date" gorm:"column:business_date"`
	LocationID    uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	VariantID     uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	LotID         *uuid.UUID      `json:"lot_id" gorm:"column:lot_id"`
	SerialID      *uuid.UUID      `json:"serial_id" gorm:"column:serial_id"`
	Qty           decimal.Decimal `json:"qty" gorm:"column:qty"`
	UnitCost      decimal.Decimal `json:"unit_cost" gorm:"column:unit_cost"`
	TotalCost     decimal.Decimal `json:"total_cost" gorm:"column:total_cost"`
	CurrencyCode  string          `json:"currency_code" gorm:"column:currency_code"`
	MovementType  string          `json:"movement_type" gorm:"column:movement_type"`
	SourceDocType *string         `json:"source_doc_type" gorm:"column:source_doc_type"`
	SourceDocID   *uuid.UUID      `json:"source_doc_id" gorm:"column:source_doc_id"`
	ReasonCodeID  *uuid.UUID      `json:"reason_code_id" gorm:"column:reason_code_id"`
	OccurredAt    time.Time       `json:"occurred_at" gorm:"column:occurred_at"`
	CreatedBy     *uuid.UUID      `json:"created_by" gorm:"column:created_by"`
}

type ReasonCode struct {
	ID            uuid.UUID `json:"id" gorm:"column:id"`
	Code          string    `json:"code" gorm:"column:code"`
	Name          string    `json:"name" gorm:"column:name"`
	Direction     string    `json:"direction" gorm:"column:direction"`
	GLAccountHint *string   `json:"gl_account_hint" gorm:"column:gl_account_hint"`
	Status        string    `json:"status" gorm:"column:status"`
}

type Lot struct {
	ID             uuid.UUID        `json:"id" gorm:"column:id"`
	VariantID      uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	LotNo          string           `json:"lot_no" gorm:"column:lot_no"`
	ExpiryDate     *time.Time       `json:"expiry_date" gorm:"column:expiry_date"`
	ManufacturedOn *time.Time       `json:"manufactured_on" gorm:"column:manufactured_on"`
	SupplierID     *uuid.UUID       `json:"supplier_id" gorm:"column:supplier_id"`
	UnitCost       *decimal.Decimal `json:"unit_cost" gorm:"column:unit_cost"`
	CurrencyCode   *string          `json:"currency_code" gorm:"column:currency_code"`
	Status         string           `json:"status" gorm:"column:status"`
	Version        int              `json:"version" gorm:"column:version"`
}

type Serial struct {
	ID                uuid.UUID  `json:"id" gorm:"column:id"`
	VariantID         uuid.UUID  `json:"variant_id" gorm:"column:variant_id"`
	SerialNo          string     `json:"serial_no" gorm:"column:serial_no"`
	LotID             *uuid.UUID `json:"lot_id" gorm:"column:lot_id"`
	Status            string     `json:"status" gorm:"column:status"`
	CurrentLocationID *uuid.UUID `json:"current_location_id" gorm:"column:current_location_id"`
}

// ------------------------------------------------------------- documents --

type Adjustment struct {
	ID             uuid.UUID        `json:"id" gorm:"column:id"`
	LocationID     uuid.UUID        `json:"location_id" gorm:"column:location_id"`
	DocNo          *string          `json:"doc_no" gorm:"column:doc_no"`
	BusinessDate   *time.Time       `json:"business_date" gorm:"column:business_date"`
	ReasonCodeID   *uuid.UUID       `json:"reason_code_id" gorm:"column:reason_code_id"`
	Status         string           `json:"status" gorm:"column:status"`
	Notes          *string          `json:"notes" gorm:"column:notes"`
	PostedAt       *time.Time       `json:"posted_at" gorm:"column:posted_at"`
	ReversedAt     *time.Time       `json:"reversed_at" gorm:"column:reversed_at"`
	ReversalReason *string          `json:"reversal_reason" gorm:"column:reversal_reason"`
	CreatedAt      time.Time        `json:"created_at" gorm:"column:created_at"`
	Version        int              `json:"version" gorm:"column:version"`
	Lines          []AdjustmentLine `json:"lines,omitempty" gorm:"-"`
}

type AdjustmentLine struct {
	ID           uuid.UUID        `json:"id" gorm:"column:id"`
	LineNo       int              `json:"line_no" gorm:"column:line_no"`
	VariantID    uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	LotID        *uuid.UUID       `json:"lot_id" gorm:"column:lot_id"`
	SerialID     *uuid.UUID       `json:"serial_id" gorm:"column:serial_id"`
	Qty          decimal.Decimal  `json:"qty" gorm:"column:qty"`
	UnitCost     *decimal.Decimal `json:"unit_cost" gorm:"column:unit_cost"`
	ReasonCodeID *uuid.UUID       `json:"reason_code_id" gorm:"column:reason_code_id"`
	Notes        *string          `json:"notes" gorm:"column:notes"`
}

type Transfer struct {
	ID                uuid.UUID      `json:"id" gorm:"column:id"`
	DocNo             *string        `json:"doc_no" gorm:"column:doc_no"`
	SourceLocationID  uuid.UUID      `json:"source_location_id" gorm:"column:source_location_id"`
	DestLocationID    uuid.UUID      `json:"dest_location_id" gorm:"column:dest_location_id"`
	TransitLocationID *uuid.UUID     `json:"transit_location_id" gorm:"column:transit_location_id"`
	IsIntercompany    bool           `json:"is_intercompany" gorm:"column:is_intercompany"`
	Status            string         `json:"status" gorm:"column:status"`
	ExpectedAt        *time.Time     `json:"expected_at" gorm:"column:expected_at"`
	ShippedAt         *time.Time     `json:"shipped_at" gorm:"column:shipped_at"`
	ReceivedAt        *time.Time     `json:"received_at" gorm:"column:received_at"`
	Notes             *string        `json:"notes" gorm:"column:notes"`
	CreatedAt         time.Time      `json:"created_at" gorm:"column:created_at"`
	Version           int            `json:"version" gorm:"column:version"`
	Lines             []TransferLine `json:"lines,omitempty" gorm:"-"`
}

type TransferLine struct {
	ID           uuid.UUID        `json:"id" gorm:"column:id"`
	LineNo       int              `json:"line_no" gorm:"column:line_no"`
	VariantID    uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	LotID        *uuid.UUID       `json:"lot_id" gorm:"column:lot_id"`
	SerialID     *uuid.UUID       `json:"serial_id" gorm:"column:serial_id"`
	QtyRequested decimal.Decimal  `json:"qty_requested" gorm:"column:qty_requested"`
	QtyShipped   *decimal.Decimal `json:"qty_shipped" gorm:"column:qty_shipped"`
	QtyReceived  decimal.Decimal  `json:"qty_received" gorm:"column:qty_received"`
	QtyVariance  decimal.Decimal  `json:"qty_variance" gorm:"column:qty_variance"`
	UnitCost     *decimal.Decimal `json:"unit_cost" gorm:"column:unit_cost"`
}

type Count struct {
	ID         uuid.UUID   `json:"id" gorm:"column:id"`
	DocNo      *string     `json:"doc_no" gorm:"column:doc_no"`
	LocationID uuid.UUID   `json:"location_id" gorm:"column:location_id"`
	CountType  string      `json:"count_type" gorm:"column:count_type"`
	CategoryID *uuid.UUID  `json:"category_id" gorm:"column:category_id"`
	Status     string      `json:"status" gorm:"column:status"`
	SnapshotAt *time.Time  `json:"snapshot_at" gorm:"column:snapshot_at"`
	PostedAt   *time.Time  `json:"posted_at" gorm:"column:posted_at"`
	Notes      *string     `json:"notes" gorm:"column:notes"`
	CreatedAt  time.Time   `json:"created_at" gorm:"column:created_at"`
	Version    int         `json:"version" gorm:"column:version"`
	Lines      []CountLine `json:"lines,omitempty" gorm:"-"`
}

type CountLine struct {
	ID         uuid.UUID        `json:"id" gorm:"column:id"`
	VariantID  uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	SKU        string           `json:"sku" gorm:"column:sku"`
	LotID      *uuid.UUID       `json:"lot_id" gorm:"column:lot_id"`
	SystemQty  *decimal.Decimal `json:"system_qty" gorm:"column:system_qty"`
	CountedQty *decimal.Decimal `json:"counted_qty" gorm:"column:counted_qty"`
	Variance   *decimal.Decimal `json:"variance" gorm:"column:variance"`
	CountedAt  *time.Time       `json:"counted_at" gorm:"column:counted_at"`
	Notes      *string          `json:"notes" gorm:"column:notes"`
}

type Reservation struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	LocationID    uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	VariantID     uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	Qty           decimal.Decimal `json:"qty" gorm:"column:qty"`
	Status        string          `json:"status" gorm:"column:status"`
	ExpiresAt     *time.Time      `json:"expires_at" gorm:"column:expires_at"`
	SourceDocType *string         `json:"source_doc_type" gorm:"column:source_doc_type"`
	SourceDocID   *uuid.UUID      `json:"source_doc_id" gorm:"column:source_doc_id"`
	ClosedAt      *time.Time      `json:"closed_at" gorm:"column:closed_at"`
	CreatedAt     time.Time       `json:"created_at" gorm:"column:created_at"`
}

type ReplenishmentRule struct {
	ID                  uuid.UUID        `json:"id" gorm:"column:id"`
	OrgUnitID           uuid.UUID        `json:"org_unit_id" gorm:"column:org_unit_id"`
	VariantID           uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	MinQty              *decimal.Decimal `json:"min_qty" gorm:"column:min_qty"`
	MaxQty              *decimal.Decimal `json:"max_qty" gorm:"column:max_qty"`
	ReorderPoint        *decimal.Decimal `json:"reorder_point" gorm:"column:reorder_point"`
	ReorderQty          *decimal.Decimal `json:"reorder_qty" gorm:"column:reorder_qty"`
	SafetyStock         decimal.Decimal  `json:"safety_stock" gorm:"column:safety_stock"`
	ReviewCycleDays     *int             `json:"review_cycle_days" gorm:"column:review_cycle_days"`
	LeadTimeDays        *int             `json:"lead_time_days" gorm:"column:lead_time_days"`
	PreferredSupplierID *uuid.UUID       `json:"preferred_supplier_id" gorm:"column:preferred_supplier_id"`
	SourceLocationID    *uuid.UUID       `json:"source_location_id" gorm:"column:source_location_id"`
	IsActive            bool             `json:"is_active" gorm:"column:is_active"`
	Version             int              `json:"version" gorm:"column:version"`
}

type ReplenishmentStatus struct {
	VariantID           uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	OnHand              decimal.Decimal  `json:"on_hand" gorm:"column:on_hand"`
	Reserved            decimal.Decimal  `json:"reserved" gorm:"column:reserved"`
	OnOrder             decimal.Decimal  `json:"on_order" gorm:"column:on_order"`
	StockPosition       decimal.Decimal  `json:"stock_position" gorm:"column:stock_position"`
	ReorderPoint        *decimal.Decimal `json:"reorder_point" gorm:"column:reorder_point"`
	MaxQty              *decimal.Decimal `json:"max_qty" gorm:"column:max_qty"`
	PreferredSupplierID *uuid.UUID       `json:"preferred_supplier_id" gorm:"column:preferred_supplier_id"`
	SourceLocationID    *uuid.UUID       `json:"source_location_id" gorm:"column:source_location_id"`
	NeedsOrder          bool             `json:"needs_order" gorm:"column:needs_order"`
	SuggestedQty        decimal.Decimal  `json:"suggested_qty" gorm:"column:suggested_qty"`
}

type ExpiringLot struct {
	LocationID   uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	VariantID    uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	LotID        uuid.UUID       `json:"lot_id" gorm:"column:lot_id"`
	LotNo        string          `json:"lot_no" gorm:"column:lot_no"`
	ExpiryDate   time.Time       `json:"expiry_date" gorm:"column:expiry_date"`
	Status       string          `json:"status" gorm:"column:status"`
	OnHand       decimal.Decimal `json:"on_hand" gorm:"column:on_hand"`
	DaysToExpiry int             `json:"days_to_expiry" gorm:"column:days_to_expiry"`
}
