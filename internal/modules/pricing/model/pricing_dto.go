package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type CreatePriceListRequest struct {
	OwnerOrgUnitID   uuid.UUID  `json:"owner_org_unit_id" validate:"required"`
	Code             string     `json:"code" validate:"required,max=50"`
	Name             string     `json:"name" validate:"required,max=200"`
	ListType         string     `json:"list_type" validate:"omitempty,oneof=retail wholesale member staff channel promo"`
	CurrencyCode     string     `json:"currency_code" validate:"required,len=3,uppercase"`
	PricesIncludeTax *bool      `json:"prices_include_tax"`
	ValidFrom        *time.Time `json:"valid_from"`
	ValidTo          *time.Time `json:"valid_to" validate:"omitempty,gtfield=ValidFrom"`
	Status           string     `json:"status" validate:"omitempty,oneof=draft active"`
}

type CreateAssignmentRequest struct {
	OrgUnitID       uuid.UUID  `json:"org_unit_id" validate:"required"`
	Channel         string     `json:"channel" validate:"omitempty,oneof=any pos ecommerce marketplace delivery b2b"`
	CustomerGroupID *uuid.UUID `json:"customer_group_id"`
	Priority        int        `json:"priority"`
	ValidFrom       *time.Time `json:"valid_from"`
	ValidTo         *time.Time `json:"valid_to"`
}

// SetPriceRequest publishes a price from valid_from (default now). The open
// row for the same (variant, uom, min_qty) is closed at that instant; history
// is never overwritten.
type SetPriceRequest struct {
	VariantID uuid.UUID        `json:"variant_id" validate:"required"`
	UomID     uuid.UUID        `json:"uom_id" validate:"required"`
	MinQty    *decimal.Decimal `json:"min_qty"`
	Price     decimal.Decimal  `json:"price" validate:"dgte0"`
	ValidFrom *time.Time       `json:"valid_from"`
}

type ResolveQuery struct {
	LocationID      uuid.UUID  `query:"location_id" validate:"required"`
	VariantID       uuid.UUID  `query:"variant_id" validate:"required"`
	UomID           uuid.UUID  `query:"uom_id" validate:"required"`
	Qty             string     `query:"qty" validate:"omitempty,numeric"`
	Channel         string     `query:"channel" validate:"omitempty,oneof=pos ecommerce marketplace delivery b2b"`
	CustomerGroupID *uuid.UUID `query:"customer_group_id"`
	Currency        string     `query:"currency" validate:"omitempty,len=3,uppercase"`
	At              *time.Time `query:"at"`
}

// QuoteRequest prices a basket at a location. Each line gives a barcode, or
// a variant_id + uom_id.
type QuoteRequest struct {
	LocationID      uuid.UUID          `json:"location_id" validate:"required"`
	Channel         string             `json:"channel" validate:"omitempty,oneof=pos ecommerce marketplace delivery b2b"`
	CustomerGroupID *uuid.UUID         `json:"customer_group_id"`
	Lines           []QuoteLineRequest `json:"lines" validate:"required,min=1,max=500,dive"`
}

type QuoteLineRequest struct {
	Barcode   string          `json:"barcode" validate:"required_without=VariantID,max=64"`
	VariantID *uuid.UUID      `json:"variant_id" validate:"required_without=Barcode"`
	UomID     *uuid.UUID      `json:"uom_id" validate:"required_with=VariantID"`
	Qty       decimal.Decimal `json:"qty" validate:"dgt0"`
}

type QuoteLine struct {
	LineNo           int             `json:"line_no"`
	VariantID        uuid.UUID       `json:"variant_id"`
	SKU              string          `json:"sku,omitempty"`
	Name             string          `json:"name,omitempty"`
	UomID            uuid.UUID       `json:"uom_id"`
	Qty              decimal.Decimal `json:"qty"`
	UnitPrice        decimal.Decimal `json:"unit_price"`
	LineTotal        decimal.Decimal `json:"line_total"`
	PricesIncludeTax bool            `json:"prices_include_tax"`
	PriceListID      uuid.UUID       `json:"price_list_id"`
	PriceListItemID  uuid.UUID       `json:"price_list_item_id"`
}

// QuoteResponse is a price preview, not a sale: taxes, discounts and
// rounding are applied by sales.post_sale (Phase 3).
type QuoteResponse struct {
	LocationID   uuid.UUID       `json:"location_id"`
	CurrencyCode string          `json:"currency_code"`
	Lines        []QuoteLine     `json:"lines"`
	Subtotal     decimal.Decimal `json:"subtotal"`
}
