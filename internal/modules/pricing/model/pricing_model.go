package model

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ----- entities -----

type PriceList struct {
	ID               uuid.UUID  `json:"id" gorm:"column:id"`
	OwnerOrgUnitID   uuid.UUID  `json:"owner_org_unit_id" gorm:"column:owner_org_unit_id"`
	Code             string     `json:"code" gorm:"column:code"`
	Name             string     `json:"name" gorm:"column:name"`
	ListType         string     `json:"list_type" gorm:"column:list_type"`
	CurrencyCode     string     `json:"currency_code" gorm:"column:currency_code"`
	PricesIncludeTax bool       `json:"prices_include_tax" gorm:"column:prices_include_tax"`
	ValidFrom        *time.Time `json:"valid_from" gorm:"column:valid_from"`
	ValidTo          *time.Time `json:"valid_to" gorm:"column:valid_to"`
	Status           string     `json:"status" gorm:"column:status"`
	Version          int        `json:"version" gorm:"column:version"`
}

type Assignment struct {
	ID              uuid.UUID  `json:"id" gorm:"column:id"`
	PriceListID     uuid.UUID  `json:"price_list_id" gorm:"column:price_list_id"`
	OrgUnitID       uuid.UUID  `json:"org_unit_id" gorm:"column:org_unit_id"`
	Channel         string     `json:"channel" gorm:"column:channel"`
	CustomerGroupID *uuid.UUID `json:"customer_group_id" gorm:"column:customer_group_id"`
	Priority        int        `json:"priority" gorm:"column:priority"`
	ValidFrom       *time.Time `json:"valid_from" gorm:"column:valid_from"`
	ValidTo         *time.Time `json:"valid_to" gorm:"column:valid_to"`
	Version         int        `json:"version" gorm:"column:version"`
}

type PriceItem struct {
	ID          uuid.UUID       `json:"id" gorm:"column:id"`
	PriceListID uuid.UUID       `json:"price_list_id" gorm:"column:price_list_id"`
	VariantID   uuid.UUID       `json:"variant_id" gorm:"column:variant_id"`
	UomID       uuid.UUID       `json:"uom_id" gorm:"column:uom_id"`
	MinQty      decimal.Decimal `json:"min_qty" gorm:"column:min_qty"`
	Price       decimal.Decimal `json:"price" gorm:"column:price"`
	ValidFrom   time.Time       `json:"valid_from" gorm:"column:valid_from"`
	ValidTo     *time.Time      `json:"valid_to" gorm:"column:valid_to"`
	Version     int             `json:"version" gorm:"column:version"`
}

// ResolvedPrice is one row of pricing.resolve_price().
type ResolvedPrice struct {
	PriceListID       uuid.UUID       `json:"price_list_id" gorm:"column:price_list_id"`
	PriceListItemID   uuid.UUID       `json:"price_list_item_id" gorm:"column:price_list_item_id"`
	UnitPrice         decimal.Decimal `json:"unit_price" gorm:"column:unit_price"`
	CurrencyCode      string          `json:"currency_code" gorm:"column:currency_code"`
	PricesIncludeTax  bool            `json:"prices_include_tax" gorm:"column:prices_include_tax"`
	AssignedOrgUnitID uuid.UUID       `json:"assigned_org_unit_id" gorm:"column:assigned_org_unit_id"`
}
