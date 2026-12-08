// Package model: catalog entities and DTOs. Other modules may import this
// package (it is catalog's public data contract) but never catalog's
// repository or script packages.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Product struct {
	ID                 uuid.UUID        `json:"id" gorm:"column:id"`
	OwnerOrgUnitID     uuid.UUID        `json:"owner_org_unit_id" gorm:"column:owner_org_unit_id"`
	Code               string           `json:"code" gorm:"column:code"`
	Name               string           `json:"name" gorm:"column:name"`
	ShortName          *string          `json:"short_name" gorm:"column:short_name"`
	Description        *string          `json:"description" gorm:"column:description"`
	CategoryID         *uuid.UUID       `json:"category_id" gorm:"column:category_id"`
	BrandID            *uuid.UUID       `json:"brand_id" gorm:"column:brand_id"`
	ProductType        string           `json:"product_type" gorm:"column:product_type"`
	InventoryMode      string           `json:"inventory_mode" gorm:"column:inventory_mode"`
	TrackingMode       string           `json:"tracking_mode" gorm:"column:tracking_mode"`
	BaseUomID          uuid.UUID        `json:"base_uom_id" gorm:"column:base_uom_id"`
	TaxCategoryID      uuid.UUID        `json:"tax_category_id" gorm:"column:tax_category_id"`
	IsWeighed          bool             `json:"is_weighed" gorm:"column:is_weighed"`
	IsSellable         bool             `json:"is_sellable" gorm:"column:is_sellable"`
	IsPurchasable      bool             `json:"is_purchasable" gorm:"column:is_purchasable"`
	IsReturnable       bool             `json:"is_returnable" gorm:"column:is_returnable"`
	AllowPriceOverride bool             `json:"allow_price_override" gorm:"column:allow_price_override"`
	AgeRestrictedMin   *int             `json:"age_restricted_min" gorm:"column:age_restricted_min"`
	ShelfLifeDays      *int             `json:"shelf_life_days" gorm:"column:shelf_life_days"`
	HasVariants        bool             `json:"has_variants" gorm:"column:has_variants"`
	Attributes         pgtype.JSON      `json:"attributes" gorm:"column:attributes"`
	Tags               pgtype.TextArray `json:"tags" gorm:"column:tags"`
	Status             string           `json:"status" gorm:"column:status"`
	Version            int              `json:"version" gorm:"column:version"`
	ChangeSeq          int64            `json:"change_seq" gorm:"column:change_seq"`
	CreatedAt          time.Time        `json:"created_at" gorm:"column:created_at"`
	UpdatedAt          time.Time        `json:"updated_at" gorm:"column:updated_at"`

	Variants []Variant `json:"variants,omitempty" gorm:"-"`
}

type Variant struct {
	ID           uuid.UUID           `json:"id" gorm:"column:id"`
	ProductID    uuid.UUID           `json:"product_id" gorm:"column:product_id"`
	SKU          string              `json:"sku" gorm:"column:sku"`
	Name         *string             `json:"name" gorm:"column:name"`
	VariantLabel *string             `json:"variant_label" gorm:"column:variant_label"`
	IsDefault    bool                `json:"is_default" gorm:"column:is_default"`
	WeightG      decimal.NullDecimal `json:"weight_g" gorm:"column:weight_g"`
	Attributes   pgtype.JSON         `json:"attributes" gorm:"column:attributes"`
	SortOrder    int                 `json:"sort_order" gorm:"column:sort_order"`
	Status       string              `json:"status" gorm:"column:status"`
	Version      int                 `json:"version" gorm:"column:version"`
	ChangeSeq    int64               `json:"change_seq" gorm:"column:change_seq"`

	Barcodes []Barcode `json:"barcodes,omitempty" gorm:"-"`
}

type Barcode struct {
	ID          uuid.UUID  `json:"id" gorm:"column:id"`
	VariantID   uuid.UUID  `json:"variant_id" gorm:"column:variant_id"`
	UomID       *uuid.UUID `json:"uom_id" gorm:"column:uom_id"`
	Barcode     string     `json:"barcode" gorm:"column:barcode"`
	BarcodeType string     `json:"barcode_type" gorm:"column:barcode_type"`
	IsPrimary   bool       `json:"is_primary" gorm:"column:is_primary"`
	ChangeSeq   int64      `json:"change_seq" gorm:"column:change_seq"`
}

type Uom struct {
	ID          uuid.UUID           `json:"id" gorm:"column:id"`
	Code        string              `json:"code" gorm:"column:code"`
	Name        string              `json:"name" gorm:"column:name"`
	UomClass    string              `json:"uom_class" gorm:"column:uom_class"`
	Decimals    int                 `json:"decimals" gorm:"column:decimals"`
	ClassFactor decimal.NullDecimal `json:"class_factor" gorm:"column:class_factor"`
}

type Category struct {
	ID             uuid.UUID  `json:"id" gorm:"column:id"`
	OwnerOrgUnitID uuid.UUID  `json:"owner_org_unit_id" gorm:"column:owner_org_unit_id"`
	ParentID       *uuid.UUID `json:"parent_id" gorm:"column:parent_id"`
	Code           string     `json:"code" gorm:"column:code"`
	Name           string     `json:"name" gorm:"column:name"`
	Depth          int        `json:"depth" gorm:"column:depth"`
	SortOrder      int        `json:"sort_order" gorm:"column:sort_order"`
	Status         string     `json:"status" gorm:"column:status"`
}

// ScanResult is what a POS gets back when it scans a barcode at a location:
// the item snapshot plus its effective (assortment-aware) availability.
type ScanResult struct {
	Barcode            string    `json:"barcode" gorm:"column:barcode"`
	UomID              uuid.UUID `json:"uom_id" gorm:"column:uom_id"`
	VariantID          uuid.UUID `json:"variant_id" gorm:"column:variant_id"`
	SKU                string    `json:"sku" gorm:"column:sku"`
	DisplayName        string    `json:"display_name" gorm:"column:display_name"`
	VariantLabel       *string   `json:"variant_label" gorm:"column:variant_label"`
	ProductID          uuid.UUID `json:"product_id" gorm:"column:product_id"`
	ProductType        string    `json:"product_type" gorm:"column:product_type"`
	InventoryMode      string    `json:"inventory_mode" gorm:"column:inventory_mode"`
	TrackingMode       string    `json:"tracking_mode" gorm:"column:tracking_mode"`
	BaseUomID          uuid.UUID `json:"base_uom_id" gorm:"column:base_uom_id"`
	TaxCategoryID      uuid.UUID `json:"tax_category_id" gorm:"column:tax_category_id"`
	IsWeighed          bool      `json:"is_weighed" gorm:"column:is_weighed"`
	AllowPriceOverride bool      `json:"allow_price_override" gorm:"column:allow_price_override"`
	AgeRestrictedMin   *int      `json:"age_restricted_min" gorm:"column:age_restricted_min"`
	IsVisible          bool      `json:"is_visible" gorm:"column:is_visible"`
	IsRanged           bool      `json:"is_ranged" gorm:"column:is_ranged"`
	IsSellable         bool      `json:"is_sellable" gorm:"column:is_sellable"`
	LocationID         uuid.UUID `json:"location_id" gorm:"column:location_id"`
	LocationOrgUnitID  uuid.UUID `json:"-" gorm:"column:location_org_unit_id"`
}
