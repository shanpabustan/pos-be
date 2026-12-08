package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// DiscountType is a configured discount (statutory SC/PWD, manual, ...).
type DiscountType struct {
	ID                 uuid.UUID        `json:"id" gorm:"column:id"`
	OwnerOrgUnitID     uuid.UUID        `json:"owner_org_unit_id" gorm:"column:owner_org_unit_id"`
	Code               string           `json:"code" gorm:"column:code"`
	Name               string           `json:"name" gorm:"column:name"`
	Scope              string           `json:"scope" gorm:"column:scope"`
	CalcMethod         string           `json:"calc_method" gorm:"column:calc_method"`
	DefaultValue       *decimal.Decimal `json:"default_value" gorm:"column:default_value"`
	MaxValue           *decimal.Decimal `json:"max_value" gorm:"column:max_value"`
	Base               string           `json:"base" gorm:"column:base"`
	TaxEffect          string           `json:"tax_effect" gorm:"column:tax_effect"`
	IsStatutory        bool             `json:"is_statutory" gorm:"column:is_statutory"`
	IsStackable        bool             `json:"is_stackable" gorm:"column:is_stackable"`
	ExcludesPromotions bool             `json:"excludes_promotions" gorm:"column:excludes_promotions"`
	RequiresApproval   bool             `json:"requires_approval" gorm:"column:requires_approval"`
	RequiredPermission *string          `json:"required_permission" gorm:"column:required_permission"`
	CaptureFields      pgtype.JSON      `json:"capture_fields" gorm:"column:capture_fields"`
	Status             string           `json:"status" gorm:"column:status"`
}

// Promotion definitions; the POS evaluates conditions/rewards and the server
// validates the result in sales.post_sale.
type Promotion struct {
	ID             uuid.UUID   `json:"id" gorm:"column:id"`
	OwnerOrgUnitID uuid.UUID   `json:"owner_org_unit_id" gorm:"column:owner_org_unit_id"`
	Code           string      `json:"code" gorm:"column:code"`
	Name           string      `json:"name" gorm:"column:name"`
	ReceiptLabel   *string     `json:"receipt_label" gorm:"column:receipt_label"`
	PromoType      string      `json:"promo_type" gorm:"column:promo_type"`
	Conditions     pgtype.JSON `json:"conditions" gorm:"column:conditions"`
	Rewards        pgtype.JSON `json:"rewards" gorm:"column:rewards"`
	Priority       int         `json:"priority" gorm:"column:priority"`
	IsStackable    bool        `json:"is_stackable" gorm:"column:is_stackable"`
	RequiresCoupon bool        `json:"requires_coupon" gorm:"column:requires_coupon"`
	StartsAt       time.Time   `json:"starts_at" gorm:"column:starts_at"`
	EndsAt         *time.Time  `json:"ends_at" gorm:"column:ends_at"`
	Status         string      `json:"status" gorm:"column:status"`
}

type PromotionFilter struct {
	ActiveOnly bool `query:"active_only"`
}
