package model

import (
	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type ProductFilter struct {
	Q          string     `query:"q" validate:"omitempty,max=100"`
	Status     string     `query:"status" validate:"omitempty,oneof=draft active discontinued archived"`
	CategoryID *uuid.UUID `query:"category_id"`
	BrandID    *uuid.UUID `query:"brand_id"`
}

type CreateBarcodeRequest struct {
	Barcode     string     `json:"barcode" validate:"required,max=64"`
	BarcodeType string     `json:"barcode_type" validate:"omitempty,oneof=EAN13 EAN8 UPCA UPCE CODE128 QR PLU INTERNAL"`
	UomID       *uuid.UUID `json:"uom_id"`
	IsPrimary   bool       `json:"is_primary"`
}

type CreateVariantRequest struct {
	SKU          string                 `json:"sku" validate:"required,max=64"`
	Name         *string                `json:"name" validate:"omitempty,max=300"`
	VariantLabel *string                `json:"variant_label" validate:"omitempty,max=100"`
	IsDefault    bool                   `json:"is_default"`
	WeightG      *decimal.Decimal       `json:"weight_g"`
	Attributes   pgtype.JSON            `json:"attributes"`
	SortOrder    int                    `json:"sort_order"`
	Barcodes     []CreateBarcodeRequest `json:"barcodes" validate:"dive"`
}

// CreateProductRequest creates a product with its variants and barcodes in
// one transaction. With no variants, a default variant (sku = code) is made.
// Item-model rules (tracking needs stocked, bundles use components, ...) are
// enforced by CHECK constraints in the schema: the single source of truth.
type CreateProductRequest struct {
	OwnerOrgUnitID     uuid.UUID              `json:"owner_org_unit_id" validate:"required"`
	Code               string                 `json:"code" validate:"required,max=64"`
	Name               string                 `json:"name" validate:"required,max=300"`
	ShortName          *string                `json:"short_name" validate:"omitempty,max=60"`
	Description        *string                `json:"description" validate:"omitempty,max=4000"`
	CategoryID         *uuid.UUID             `json:"category_id"`
	BrandID            *uuid.UUID             `json:"brand_id"`
	ProductType        string                 `json:"product_type" validate:"omitempty,oneof=standard service bundle modifier recipe gift_card fee deposit"`
	InventoryMode      string                 `json:"inventory_mode" validate:"omitempty,oneof=stocked components recipe none"`
	TrackingMode       string                 `json:"tracking_mode" validate:"omitempty,oneof=none lot serial"`
	BaseUomID          uuid.UUID              `json:"base_uom_id" validate:"required"`
	TaxCategoryID      uuid.UUID              `json:"tax_category_id" validate:"required"`
	IsWeighed          bool                   `json:"is_weighed"`
	IsSellable         *bool                  `json:"is_sellable"`
	IsPurchasable      *bool                  `json:"is_purchasable"`
	IsReturnable       *bool                  `json:"is_returnable"`
	AllowPriceOverride bool                   `json:"allow_price_override"`
	AgeRestrictedMin   *int                   `json:"age_restricted_min" validate:"omitempty,min=0,max=100"`
	ShelfLifeDays      *int                   `json:"shelf_life_days" validate:"omitempty,min=0"`
	Attributes         pgtype.JSON            `json:"attributes"`
	Tags               []string               `json:"tags" validate:"dive,max=50"`
	Status             string                 `json:"status" validate:"omitempty,oneof=draft active"`
	Variants           []CreateVariantRequest `json:"variants" validate:"dive"`
}

// UpdateProductRequest is a partial update guarded by optimistic locking.
type UpdateProductRequest struct {
	Version            int         `json:"version" validate:"required,min=1"`
	Name               *string     `json:"name" validate:"omitempty,max=300"`
	ShortName          *string     `json:"short_name" validate:"omitempty,max=60"`
	Description        *string     `json:"description" validate:"omitempty,max=4000"`
	CategoryID         *uuid.UUID  `json:"category_id"`
	BrandID            *uuid.UUID  `json:"brand_id"`
	IsSellable         *bool       `json:"is_sellable"`
	IsPurchasable      *bool       `json:"is_purchasable"`
	IsReturnable       *bool       `json:"is_returnable"`
	AllowPriceOverride *bool       `json:"allow_price_override"`
	AgeRestrictedMin   *int        `json:"age_restricted_min" validate:"omitempty,min=0,max=100"`
	ShelfLifeDays      *int        `json:"shelf_life_days" validate:"omitempty,min=0"`
	Attributes         pgtype.JSON `json:"attributes"`
	Tags               []string    `json:"tags" validate:"omitempty,dive,max=50"`
	Status             *string     `json:"status" validate:"omitempty,oneof=draft active discontinued archived"`
}

// ChangesResponse is one page of the incremental sync feed. Clients store
// next_cursor and re-pull with an overlap (see README §Sync).
type ChangesResponse[T any] struct {
	Items      []T   `json:"items"`
	NextCursor int64 `json:"next_cursor"`
	HasMore    bool  `json:"has_more"`
}
