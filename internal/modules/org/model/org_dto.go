package model

import (
	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

type CreateOrgUnitRequest struct {
	ParentID      uuid.UUID   `json:"parent_id" validate:"required"`
	UnitType      string      `json:"unit_type" validate:"required,oneof=brand division region area group"`
	Code          string      `json:"code" validate:"required,max=50"`
	Name          string      `json:"name" validate:"required,max=200"`
	OwnershipType *string     `json:"ownership_type" validate:"omitempty,oneof=corporate franchise licensed partner"`
	Attributes    pgtype.JSON `json:"attributes"`
}

type UpdateOrgUnitRequest struct {
	Version       int         `json:"version" validate:"required,min=1"`
	Name          *string     `json:"name" validate:"omitempty,max=200"`
	Status        *string     `json:"status" validate:"omitempty,oneof=active inactive archived"`
	OwnershipType *string     `json:"ownership_type" validate:"omitempty,oneof=corporate franchise licensed partner"`
	Attributes    pgtype.JSON `json:"attributes"`
}

type MoveOrgUnitRequest struct {
	Version  int       `json:"version" validate:"required,min=1"`
	ParentID uuid.UUID `json:"parent_id" validate:"required"`
}

// CreateLegalEntityRequest creates the legal_entity org node and its
// org.legal_entities row in one transaction.
type CreateLegalEntityRequest struct {
	ParentID           uuid.UUID   `json:"parent_id" validate:"required"`
	Code               string      `json:"code" validate:"required,max=50"`
	RegisteredName     string      `json:"registered_name" validate:"required,max=300"`
	TradeName          *string     `json:"trade_name" validate:"omitempty,max=300"`
	TaxID              *string     `json:"tax_id" validate:"omitempty,max=50"`
	IsVATRegistered    *bool       `json:"is_vat_registered"`
	OwnershipType      *string     `json:"ownership_type" validate:"omitempty,oneof=corporate franchise licensed partner"`
	CountryCode        string      `json:"country_code" validate:"required,len=2,uppercase"`
	FunctionalCurrency string      `json:"functional_currency" validate:"required,len=3,uppercase"`
	Address            pgtype.JSON `json:"address"`
}

type LegalEntityResponse struct {
	OrgUnit     OrgUnit     `json:"org_unit"`
	LegalEntity LegalEntity `json:"legal_entity"`
}

// CreateLocationRequest creates the location org node (a leaf under a legal
// entity or below it) and its org.locations row. timezone / currency_code
// default to the tenant's.
type CreateLocationRequest struct {
	ParentID       uuid.UUID   `json:"parent_id" validate:"required"`
	Code           string      `json:"code" validate:"required,max=50"`
	Name           string      `json:"name" validate:"required,max=200"`
	LocationType   string      `json:"location_type" validate:"required,oneof=store warehouse commissary virtual_transit virtual_damaged virtual_quarantine"`
	Timezone       *string     `json:"timezone" validate:"omitempty,max=64"`
	CurrencyCode   *string     `json:"currency_code" validate:"omitempty,len=3,uppercase"`
	IsSellable     *bool       `json:"is_sellable"`
	IsStockHolding *bool       `json:"is_stock_holding"`
	Address        pgtype.JSON `json:"address"`
	OpenedOn       *string     `json:"opened_on" validate:"omitempty,datetime=2006-01-02"`
}

type UpdateLocationRequest struct {
	Version           int         `json:"version" validate:"required,min=1"`
	Name              *string     `json:"name" validate:"omitempty,max=200"`
	Status            *string     `json:"status" validate:"omitempty,oneof=planned active temporarily_closed closed"`
	IsSellable        *bool       `json:"is_sellable"`
	IsStockHolding    *bool       `json:"is_stock_holding"`
	TaxJurisdictionID *uuid.UUID  `json:"tax_jurisdiction_id"`
	Address           pgtype.JSON `json:"address"`
}

type LocationFilter struct {
	Status       string `query:"status" validate:"omitempty,oneof=planned active temporarily_closed closed"`
	LocationType string `query:"location_type" validate:"omitempty,oneof=store warehouse commissary virtual_transit virtual_damaged virtual_quarantine"`
	Q            string `query:"q" validate:"omitempty,max=100"`
}

type CreateTerminalRequest struct {
	Code            string  `json:"code" validate:"required,max=30"`
	Name            string  `json:"name" validate:"required,max=100"`
	TerminalType    string  `json:"terminal_type" validate:"omitempty,oneof=pos kiosk handheld kds self_checkout"`
	SerialNo        *string `json:"serial_no" validate:"omitempty,max=100"`
	FiscalPermitNo  *string `json:"fiscal_permit_no" validate:"omitempty,max=100"`
	FiscalMachineID *string `json:"fiscal_machine_id" validate:"omitempty,max=100"`
}

type UpdateTerminalRequest struct {
	Version         int         `json:"version" validate:"required,min=1"`
	Name            *string     `json:"name" validate:"omitempty,max=100"`
	Status          *string     `json:"status" validate:"omitempty,oneof=pending active suspended retired"`
	FiscalPermitNo  *string     `json:"fiscal_permit_no" validate:"omitempty,max=100"`
	FiscalMachineID *string     `json:"fiscal_machine_id" validate:"omitempty,max=100"`
	Settings        pgtype.JSON `json:"settings"`
}

type CreateSequenceRequest struct {
	ScopeType   string     `json:"scope_type" validate:"required,oneof=tenant legal_entity location terminal"`
	ScopeID     *uuid.UUID `json:"scope_id" validate:"required_unless=ScopeType tenant,excluded_if=ScopeType tenant"`
	DocType     string     `json:"doc_type" validate:"required,max=50"`
	Prefix      string     `json:"prefix" validate:"max=20"`
	Suffix      string     `json:"suffix" validate:"max=20"`
	Padding     int        `json:"padding" validate:"omitempty,min=1,max=20"`
	NextValue   int64      `json:"next_value" validate:"omitempty,min=1"`
	ResetPolicy string     `json:"reset_policy" validate:"omitempty,oneof=never yearly monthly daily"`
	Timezone    string     `json:"timezone" validate:"omitempty,max=64"`
	MaxValue    *int64     `json:"max_value" validate:"omitempty,min=1"`
}

type ReserveBlockRequest struct {
	TerminalID uuid.UUID `json:"terminal_id" validate:"required"`
	Size       int       `json:"size" validate:"required,min=1,max=100000"`
}
