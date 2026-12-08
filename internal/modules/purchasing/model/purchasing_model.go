// Package model: purchasing entities and DTOs.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Supplier struct {
	ID               uuid.UUID   `json:"id" gorm:"column:id"`
	OwnerOrgUnitID   uuid.UUID   `json:"owner_org_unit_id" gorm:"column:owner_org_unit_id"`
	Code             string      `json:"code" gorm:"column:code"`
	Name             string      `json:"name" gorm:"column:name"`
	LegalName        *string     `json:"legal_name" gorm:"column:legal_name"`
	TaxID            *string     `json:"tax_id" gorm:"column:tax_id"`
	CurrencyCode     string      `json:"currency_code" gorm:"column:currency_code"`
	PaymentTermsDays int         `json:"payment_terms_days" gorm:"column:payment_terms_days"`
	LeadTimeDays     int         `json:"lead_time_days" gorm:"column:lead_time_days"`
	Email            *string     `json:"email" gorm:"column:email"`
	Phone            *string     `json:"phone" gorm:"column:phone"`
	Address          pgtype.JSON `json:"address" gorm:"column:address"`
	Status           string      `json:"status" gorm:"column:status"`
	Version          int         `json:"version" gorm:"column:version"`
}

type SupplierItem struct {
	ID            uuid.UUID       `json:"id" gorm:"column:id"`
	SupplierID    uuid.UUID       `json:"supplier_id" gorm:"column:supplier_id"`
	VariantID     uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	SupplierSKU   *string         `json:"supplier_sku" gorm:"column:supplier_sku"`
	PurchaseUomID uuid.UUID       `json:"purchase_uom_id" gorm:"column:purchase_uom_id"`
	Cost          decimal.Decimal `json:"cost" gorm:"column:cost"`
	CurrencyCode  string          `json:"currency_code" gorm:"column:currency_code"`
	LeadTimeDays  *int            `json:"lead_time_days" gorm:"column:lead_time_days"`
	MOQ           decimal.Decimal `json:"moq" gorm:"column:moq"`
	PackMultiple  decimal.Decimal `json:"pack_multiple" gorm:"column:pack_multiple"`
	IsPreferred   bool            `json:"is_preferred" gorm:"column:is_preferred"`
	ValidFrom     time.Time       `json:"valid_from" gorm:"column:valid_from"`
	ValidTo       *time.Time      `json:"valid_to" gorm:"column:valid_to"`
}

type PurchaseOrder struct {
	ID               uuid.UUID       `json:"id" gorm:"column:id"`
	DocNo            *string         `json:"doc_no" gorm:"column:doc_no"`
	LegalEntityID    *uuid.UUID      `json:"legal_entity_id" gorm:"column:legal_entity_id"`
	ShipToLocationID uuid.UUID       `json:"ship_to_location_id" gorm:"column:ship_to_location_id"`
	SupplierID       uuid.UUID       `json:"supplier_id" gorm:"column:supplier_id"`
	CurrencyCode     string          `json:"currency_code" gorm:"column:currency_code"`
	FxRate           decimal.Decimal `json:"fx_rate" gorm:"column:fx_rate"`
	Status           string          `json:"status" gorm:"column:status"`
	ExpectedAt       *time.Time      `json:"expected_at" gorm:"column:expected_at"`
	ApprovedBy       *uuid.UUID      `json:"approved_by" gorm:"column:approved_by"`
	ApprovedAt       *time.Time      `json:"approved_at" gorm:"column:approved_at"`
	Subtotal         decimal.Decimal `json:"subtotal" gorm:"column:subtotal"`
	Source           string          `json:"source" gorm:"column:source"`
	Notes            *string         `json:"notes" gorm:"column:notes"`
	CreatedAt        time.Time       `json:"created_at" gorm:"column:created_at"`
	Version          int             `json:"version" gorm:"column:version"`
	Lines            []POLine        `json:"lines,omitempty" gorm:"-"`
}

type POLine struct {
	ID           uuid.UUID       `json:"id" gorm:"column:id"`
	LineNo       int             `json:"line_no" gorm:"column:line_no"`
	VariantID    uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	UomID        uuid.UUID       `json:"uom_id" gorm:"column:uom_id"`
	FactorToBase decimal.Decimal `json:"factor_to_base" gorm:"column:factor_to_base"`
	QtyOrdered   decimal.Decimal `json:"qty_ordered" gorm:"column:qty_ordered"`
	QtyReceived  decimal.Decimal `json:"qty_received" gorm:"column:qty_received"`
	QtyCancelled decimal.Decimal `json:"qty_cancelled" gorm:"column:qty_cancelled"`
	UnitCost     decimal.Decimal `json:"unit_cost" gorm:"column:unit_cost"`
	LineTotal    decimal.Decimal `json:"line_total" gorm:"column:line_total"`
	SupplierSKU  *string         `json:"supplier_sku" gorm:"column:supplier_sku"`
}

type GoodsReceipt struct {
	ID           uuid.UUID       `json:"id" gorm:"column:id"`
	DocNo        *string         `json:"doc_no" gorm:"column:doc_no"`
	POID         *uuid.UUID      `json:"po_id" gorm:"column:po_id"`
	LocationID   uuid.UUID       `json:"location_id" gorm:"column:location_id"`
	SupplierID   uuid.UUID       `json:"supplier_id" gorm:"column:supplier_id"`
	CurrencyCode string          `json:"currency_code" gorm:"column:currency_code"`
	FxRate       decimal.Decimal `json:"fx_rate" gorm:"column:fx_rate"`
	SupplierRef  *string         `json:"supplier_ref" gorm:"column:supplier_ref"`
	Status       string          `json:"status" gorm:"column:status"`
	ReceivedAt   *time.Time      `json:"received_at" gorm:"column:received_at"`
	CreatedAt    time.Time       `json:"created_at" gorm:"column:created_at"`
	Lines        []ReceiptLine   `json:"lines,omitempty" gorm:"-"`
}

type ReceiptLine struct {
	ID         uuid.UUID        `json:"id" gorm:"column:id"`
	LineNo     int              `json:"line_no" gorm:"column:line_no"`
	POLineID   *uuid.UUID       `json:"po_line_id" gorm:"column:po_line_id"`
	VariantID  uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	UomID      uuid.UUID        `json:"uom_id" gorm:"column:uom_id"`
	Qty        decimal.Decimal  `json:"qty" gorm:"column:qty"`
	UnitCost   decimal.Decimal  `json:"unit_cost" gorm:"column:unit_cost"`
	LandedCost decimal.Decimal  `json:"landed_cost" gorm:"column:landed_cost"`
	LotNo      *string          `json:"lot_no" gorm:"column:lot_no"`
	ExpiryDate *time.Time       `json:"expiry_date" gorm:"column:expiry_date"`
	SerialNos  pgtype.TextArray `json:"serial_nos" gorm:"column:serial_nos"`
	LotID      *uuid.UUID       `json:"lot_id" gorm:"column:lot_id"`
}

type SupplierReturn struct {
	ID         uuid.UUID            `json:"id" gorm:"column:id"`
	DocNo      *string              `json:"doc_no" gorm:"column:doc_no"`
	SupplierID uuid.UUID            `json:"supplier_id" gorm:"column:supplier_id"`
	LocationID uuid.UUID            `json:"location_id" gorm:"column:location_id"`
	ReceiptID  *uuid.UUID           `json:"receipt_id" gorm:"column:receipt_id"`
	Reason     *string              `json:"reason" gorm:"column:reason"`
	Status     string               `json:"status" gorm:"column:status"`
	PostedAt   *time.Time           `json:"posted_at" gorm:"column:posted_at"`
	Lines      []SupplierReturnLine `json:"lines,omitempty" gorm:"-"`
}

type SupplierReturnLine struct {
	LineNo    int              `json:"line_no" gorm:"column:line_no"`
	VariantID uuid.UUID        `json:"variant_id" gorm:"column:variant_id"`
	LotID     *uuid.UUID       `json:"lot_id" gorm:"column:lot_id"`
	SerialID  *uuid.UUID       `json:"serial_id" gorm:"column:serial_id"`
	Qty       decimal.Decimal  `json:"qty" gorm:"column:qty"`
	UnitCost  *decimal.Decimal `json:"unit_cost" gorm:"column:unit_cost"`
}

type IntercompanyDoc struct {
	ID             uuid.UUID       `json:"id" gorm:"column:id"`
	LinkID         uuid.UUID       `json:"link_id" gorm:"column:link_id"`
	DocSide        string          `json:"doc_side" gorm:"column:doc_side"`
	TransferID     uuid.UUID       `json:"transfer_id" gorm:"column:transfer_id"`
	LegalEntityID  uuid.UUID       `json:"legal_entity_id" gorm:"column:legal_entity_id"`
	CounterpartyID uuid.UUID       `json:"counterparty_id" gorm:"column:counterparty_id"`
	DocNo          string          `json:"doc_no" gorm:"column:doc_no"`
	CurrencyCode   string          `json:"currency_code" gorm:"column:currency_code"`
	NetAmount      decimal.Decimal `json:"net_amount" gorm:"column:net_amount"`
	TaxAmount      decimal.Decimal `json:"tax_amount" gorm:"column:tax_amount"`
	Total          decimal.Decimal `json:"total" gorm:"column:total"`
	Lines          pgtype.JSON     `json:"lines" gorm:"column:lines"`
	Status         string          `json:"status" gorm:"column:status"`
	CreatedAt      time.Time       `json:"created_at" gorm:"column:created_at"`
}

type RoyaltyBasis struct {
	LegalEntityID  uuid.UUID       `json:"legal_entity_id" gorm:"column:legal_entity_id"`
	RegisteredName string          `json:"registered_name" gorm:"column:registered_name"`
	Period         time.Time       `json:"period" gorm:"column:period"`
	CurrencyCode   string          `json:"currency_code" gorm:"column:currency_code"`
	SalesCount     int             `json:"sales_count" gorm:"column:sales_count"`
	GrossSales     decimal.Decimal `json:"gross_sales" gorm:"column:gross_sales"`
	VatAmount      decimal.Decimal `json:"vat_amount" gorm:"column:vat_amount"`
	NetSalesExVat  decimal.Decimal `json:"net_sales_ex_vat" gorm:"column:net_sales_ex_vat"`
}

// ------------------------------------------------------------------- DTOs --

type SupplierFilter struct {
	Q      string `query:"q" validate:"omitempty,max=100"`
	Status string `query:"status" validate:"omitempty,oneof=active on_hold archived"`
}

type CreateSupplierRequest struct {
	OwnerOrgUnitID   uuid.UUID   `json:"owner_org_unit_id" validate:"required"`
	Code             string      `json:"code" validate:"required,max=30"`
	Name             string      `json:"name" validate:"required,max=200"`
	LegalName        *string     `json:"legal_name" validate:"omitempty,max=300"`
	TaxID            *string     `json:"tax_id" validate:"omitempty,max=50"`
	CurrencyCode     string      `json:"currency_code" validate:"required,len=3,uppercase"`
	PaymentTermsDays *int        `json:"payment_terms_days" validate:"omitempty,min=0"`
	LeadTimeDays     *int        `json:"lead_time_days" validate:"omitempty,min=0"`
	Email            *string     `json:"email" validate:"omitempty,email"`
	Phone            *string     `json:"phone" validate:"omitempty,max=30"`
	Address          pgtype.JSON `json:"address"`
}

type UpdateSupplierRequest struct {
	Version          int         `json:"version" validate:"required,min=1"`
	Name             *string     `json:"name" validate:"omitempty,max=200"`
	PaymentTermsDays *int        `json:"payment_terms_days" validate:"omitempty,min=0"`
	LeadTimeDays     *int        `json:"lead_time_days" validate:"omitempty,min=0"`
	Email            *string     `json:"email" validate:"omitempty,email"`
	Phone            *string     `json:"phone" validate:"omitempty,max=30"`
	Address          pgtype.JSON `json:"address"`
	Status           *string     `json:"status" validate:"omitempty,oneof=active on_hold archived"`
}

type SupplierItemFilter struct {
	SupplierID *uuid.UUID `query:"supplier_id"`
	VariantID  *uuid.UUID `query:"variant_id"`
}

// SetSupplierItemRequest publishes a supplier cost from valid_from (closes
// the open row for the same supplier x variant x unit).
type SetSupplierItemRequest struct {
	SupplierID    uuid.UUID        `json:"supplier_id" validate:"required"`
	VariantID     uuid.UUID        `json:"variant_id" validate:"required"`
	PurchaseUomID uuid.UUID        `json:"purchase_uom_id" validate:"required"`
	SupplierSKU   *string          `json:"supplier_sku" validate:"omitempty,max=64"`
	Cost          decimal.Decimal  `json:"cost" validate:"dgte0"`
	CurrencyCode  string           `json:"currency_code" validate:"required,len=3,uppercase"`
	LeadTimeDays  *int             `json:"lead_time_days" validate:"omitempty,min=0"`
	MOQ           *decimal.Decimal `json:"moq"`
	PackMultiple  *decimal.Decimal `json:"pack_multiple"`
	IsPreferred   bool             `json:"is_preferred"`
	ValidFrom     *time.Time       `json:"valid_from"`
}

type POFilter struct {
	SupplierID *uuid.UUID `query:"supplier_id"`
	LocationID *uuid.UUID `query:"location_id"`
	Status     string     `query:"status" validate:"omitempty,max=30"`
}

type POLineInput struct {
	VariantID   uuid.UUID       `json:"variant_id" validate:"required"`
	UomID       uuid.UUID       `json:"uom_id" validate:"required"`
	QtyOrdered  decimal.Decimal `json:"qty_ordered" validate:"dgt0"`
	UnitCost    decimal.Decimal `json:"unit_cost" validate:"dgte0"`
	SupplierSKU *string         `json:"supplier_sku" validate:"omitempty,max=64"`
}

type CreatePORequest struct {
	ShipToLocationID uuid.UUID        `json:"ship_to_location_id" validate:"required"`
	SupplierID       uuid.UUID        `json:"supplier_id" validate:"required"`
	CurrencyCode     string           `json:"currency_code" validate:"required,len=3,uppercase"`
	FxRate           *decimal.Decimal `json:"fx_rate"`
	ExpectedAt       *time.Time       `json:"expected_at"`
	Notes            *string          `json:"notes" validate:"omitempty,max=1000"`
	Lines            []POLineInput    `json:"lines" validate:"required,min=1,max=1000,dive"`
}

type ReceiptLineInput struct {
	POLineID       *uuid.UUID       `json:"po_line_id"`
	VariantID      uuid.UUID        `json:"variant_id" validate:"required"`
	UomID          uuid.UUID        `json:"uom_id" validate:"required"`
	Qty            decimal.Decimal  `json:"qty" validate:"dgt0"`
	UnitCost       decimal.Decimal  `json:"unit_cost" validate:"dgte0"`
	LandedCost     *decimal.Decimal `json:"landed_cost"`
	LotNo          *string          `json:"lot_no" validate:"omitempty,max=64"`
	ExpiryDate     *string          `json:"expiry_date" validate:"omitempty,datetime=2006-01-02"`
	ManufacturedOn *string          `json:"manufactured_on" validate:"omitempty,datetime=2006-01-02"`
	SerialNos      []string         `json:"serial_nos" validate:"omitempty,max=10000,dive,required,max=100"`
}

type CreateReceiptRequest struct {
	POID         *uuid.UUID         `json:"po_id"`
	LocationID   uuid.UUID          `json:"location_id" validate:"required"`
	SupplierID   uuid.UUID          `json:"supplier_id" validate:"required"`
	CurrencyCode string             `json:"currency_code" validate:"required,len=3,uppercase"`
	FxRate       *decimal.Decimal   `json:"fx_rate"`
	SupplierRef  *string            `json:"supplier_ref" validate:"omitempty,max=100"`
	Notes        *string            `json:"notes" validate:"omitempty,max=1000"`
	Post         bool               `json:"post"`
	Lines        []ReceiptLineInput `json:"lines" validate:"required,min=1,max=1000,dive"`
}

type SupplierReturnLineInput struct {
	VariantID uuid.UUID        `json:"variant_id" validate:"required"`
	LotID     *uuid.UUID       `json:"lot_id"`
	SerialID  *uuid.UUID       `json:"serial_id"`
	Qty       decimal.Decimal  `json:"qty" validate:"dgt0"`
	UnitCost  *decimal.Decimal `json:"unit_cost"`
}

type CreateSupplierReturnRequest struct {
	SupplierID uuid.UUID                 `json:"supplier_id" validate:"required"`
	LocationID uuid.UUID                 `json:"location_id" validate:"required"`
	ReceiptID  *uuid.UUID                `json:"receipt_id"`
	Reason     *string                   `json:"reason" validate:"omitempty,max=500"`
	Post       bool                      `json:"post"`
	Lines      []SupplierReturnLineInput `json:"lines" validate:"required,min=1,max=1000,dive"`
}

type SuggestRequest struct {
	LocationID uuid.UUID `json:"location_id" validate:"required"`
}

type SuggestResult struct {
	PurchaseOrders []uuid.UUID `json:"purchase_orders"`
	Transfers      []uuid.UUID `json:"transfers"`
}

type ICFilter struct {
	TransferID    *uuid.UUID `query:"transfer_id"`
	LegalEntityID *uuid.UUID `query:"legal_entity_id"`
}

type RoyaltyFilter struct {
	LegalEntityID *uuid.UUID `query:"legal_entity_id"`
	From          string     `query:"from" validate:"omitempty,datetime=2006-01-02"`
	To            string     `query:"to" validate:"omitempty,datetime=2006-01-02"`
}
