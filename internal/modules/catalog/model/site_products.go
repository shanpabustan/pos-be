package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

// ------------------------------------------------------------ site products --
// "Site products" = the catalog as seen from one site (location): which
// variants it carries and may sell. Overrides live in catalog.assortments on
// any org node (store, region, brand, root); the nearest node wins field by
// field and NULL inherits. Tenant setting catalog.ranged_by_default decides
// what "no override anywhere" means (true = carried everywhere).

type SiteProductFilter struct {
	Q             string     `query:"q" validate:"omitempty,max=100"`
	CategoryID    *uuid.UUID `query:"category_id"`
	AvailableOnly bool       `query:"available_only"`
	OverridesOnly bool       `query:"overrides_only"` // rows with an override on this site itself
}

type SiteProduct struct {
	VariantID      uuid.UUID  `json:"variant_id" gorm:"column:variant_id"`
	ProductID      uuid.UUID  `json:"product_id" gorm:"column:product_id"`
	SKU            string     `json:"sku" gorm:"column:sku"`
	DisplayName    string     `json:"display_name" gorm:"column:display_name"`
	CategoryID     *uuid.UUID `json:"category_id" gorm:"column:category_id"`
	IsVisible      bool       `json:"is_visible" gorm:"column:is_visible"`
	IsRanged       bool       `json:"is_ranged" gorm:"column:is_ranged"`
	IsSellable     bool       `json:"is_sellable" gorm:"column:is_sellable"`
	IsPurchasable  bool       `json:"is_purchasable" gorm:"column:is_purchasable"`
	IsAvailable    bool       `json:"is_available" gorm:"column:is_available"`
	SiteOverrideID *uuid.UUID `json:"site_override_id" gorm:"column:site_override_id"`
	SiteIsRanged   *bool      `json:"site_is_ranged" gorm:"column:site_is_ranged"`
	SiteIsSellable *bool      `json:"site_is_sellable" gorm:"column:site_is_sellable"`
}

// AssortmentItem is the full override state of one variant at one node:
// a nil field inherits from the parent node.
type AssortmentItem struct {
	VariantID     uuid.UUID `json:"variant_id" validate:"required"`
	IsRanged      *bool     `json:"is_ranged"`
	IsSellable    *bool     `json:"is_sellable"`
	IsPurchasable *bool     `json:"is_purchasable"`
	DisplayName   *string   `json:"display_name" validate:"omitempty,max=200"`
	SortOrder     *int      `json:"sort_order"`
}

// SetAssortmentsRequest targets one org node: a site (location_id) or any
// org unit (org_unit_id) such as a region, to apply to every site below it.
type SetAssortmentsRequest struct {
	LocationID *uuid.UUID       `json:"location_id" validate:"required_without=OrgUnitID"`
	OrgUnitID  *uuid.UUID       `json:"org_unit_id" validate:"required_without=LocationID"`
	Items      []AssortmentItem `json:"items" validate:"required,min=1,max=500,dive"`
}

type AssortmentFilter struct {
	OrgUnitID  *uuid.UUID `query:"org_unit_id"`
	LocationID *uuid.UUID `query:"location_id"`
	VariantID  *uuid.UUID `query:"variant_id"`
}

type Assortment struct {
	ID            uuid.UUID  `json:"id" gorm:"column:id"`
	OrgUnitID     uuid.UUID  `json:"org_unit_id" gorm:"column:org_unit_id"`
	OrgUnitCode   string     `json:"org_unit_code" gorm:"column:org_unit_code"`
	OrgUnitType   string     `json:"org_unit_type" gorm:"column:org_unit_type"`
	VariantID     uuid.UUID  `json:"variant_id" gorm:"column:variant_id"`
	SKU           string     `json:"sku" gorm:"column:sku"`
	IsRanged      *bool      `json:"is_ranged" gorm:"column:is_ranged"`
	IsSellable    *bool      `json:"is_sellable" gorm:"column:is_sellable"`
	IsPurchasable *bool      `json:"is_purchasable" gorm:"column:is_purchasable"`
	DisplayName   *string    `json:"display_name" gorm:"column:display_name"`
	SortOrder     *int       `json:"sort_order" gorm:"column:sort_order"`
	UpdatedAt     time.Time  `json:"updated_at" gorm:"column:updated_at"`
	Version       int        `json:"version" gorm:"column:version"`
	LocationID    *uuid.UUID `json:"location_id" gorm:"column:location_id"`
}

type SetAssortmentsResult struct {
	OrgUnitID uuid.UUID `json:"org_unit_id"`
	Updated   int       `json:"updated"`
}

// AvailabilityChange is one row of GET /catalog/changes/availability.
type AvailabilityChange struct {
	ChangeSeq   int64     `json:"change_seq" gorm:"column:change_seq"`
	VariantID   uuid.UUID `json:"variant_id" gorm:"column:variant_id"`
	SKU         string    `json:"sku" gorm:"column:sku"`
	DisplayName string    `json:"display_name" gorm:"column:display_name"`
	IsVisible   bool      `json:"is_visible" gorm:"column:is_visible"`
	IsRanged    bool      `json:"is_ranged" gorm:"column:is_ranged"`
	IsSellable  bool      `json:"is_sellable" gorm:"column:is_sellable"`
	IsAvailable bool      `json:"is_available" gorm:"column:is_available"`
}

type AvailabilityFeed struct {
	LocationID uuid.UUID            `json:"location_id"`
	Items      []AvailabilityChange `json:"items"`
	NextCursor int64                `json:"next_cursor"`
	// RangedByDefault is the tenant's assortment mode; when it changes the
	// device must re-pull from since=0.
	RangedByDefault bool `json:"ranged_by_default"`
}

// ------------------------------------------------------------ tax categories --

type TaxCategory struct {
	ID          uuid.UUID   `json:"id" gorm:"column:id"`
	Code        string      `json:"code" gorm:"column:code"`
	Name        string      `json:"name" gorm:"column:name"`
	Description *string     `json:"description" gorm:"column:description"`
	Rates       pgtype.JSON `json:"rates" gorm:"column:rates"` // current and future rates per jurisdiction
}
