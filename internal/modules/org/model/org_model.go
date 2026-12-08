// Package model: org hierarchy entities. Trigger-maintained columns (path,
// depth, legal_entity_id, version, change_seq) are read-only here: the SQL
// never writes them.
package model

import (
	"time"

	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
)

type OrgUnit struct {
	ID            uuid.UUID   `json:"id" gorm:"column:id"`
	ParentID      *uuid.UUID  `json:"parent_id" gorm:"column:parent_id"`
	UnitType      string      `json:"unit_type" gorm:"column:unit_type"`
	Code          string      `json:"code" gorm:"column:code"`
	Name          string      `json:"name" gorm:"column:name"`
	Path          string      `json:"path" gorm:"column:path"`
	Depth         int         `json:"depth" gorm:"column:depth"`
	OwnershipType *string     `json:"ownership_type" gorm:"column:ownership_type"`
	Status        string      `json:"status" gorm:"column:status"`
	Attributes    pgtype.JSON `json:"attributes" gorm:"column:attributes"`
	Version       int         `json:"version" gorm:"column:version"`
	CreatedAt     time.Time   `json:"created_at" gorm:"column:created_at"`
	UpdatedAt     time.Time   `json:"updated_at" gorm:"column:updated_at"`
}

type LegalEntity struct {
	ID                 uuid.UUID   `json:"id" gorm:"column:id"`
	OrgUnitID          uuid.UUID   `json:"org_unit_id" gorm:"column:org_unit_id"`
	RegisteredName     string      `json:"registered_name" gorm:"column:registered_name"`
	TradeName          *string     `json:"trade_name" gorm:"column:trade_name"`
	TaxID              *string     `json:"tax_id" gorm:"column:tax_id"`
	IsVATRegistered    bool        `json:"is_vat_registered" gorm:"column:is_vat_registered"`
	CountryCode        string      `json:"country_code" gorm:"column:country_code"`
	FunctionalCurrency string      `json:"functional_currency" gorm:"column:functional_currency"`
	Address            pgtype.JSON `json:"address" gorm:"column:address"`
	Status             string      `json:"status" gorm:"column:status"`
	Version            int         `json:"version" gorm:"column:version"`
}

type Location struct {
	ID                uuid.UUID   `json:"id" gorm:"column:id"`
	OrgUnitID         uuid.UUID   `json:"org_unit_id" gorm:"column:org_unit_id"`
	LegalEntityID     uuid.UUID   `json:"legal_entity_id" gorm:"column:legal_entity_id"`
	Code              string      `json:"code" gorm:"column:code"`
	Name              string      `json:"name" gorm:"column:name"`
	LocationType      string      `json:"location_type" gorm:"column:location_type"`
	Timezone          string      `json:"timezone" gorm:"column:timezone"`
	CurrencyCode      string      `json:"currency_code" gorm:"column:currency_code"`
	TaxJurisdictionID *uuid.UUID  `json:"tax_jurisdiction_id" gorm:"column:tax_jurisdiction_id"`
	IsSellable        bool        `json:"is_sellable" gorm:"column:is_sellable"`
	IsStockHolding    bool        `json:"is_stock_holding" gorm:"column:is_stock_holding"`
	Address           pgtype.JSON `json:"address" gorm:"column:address"`
	OpenedOn          *time.Time  `json:"opened_on" gorm:"column:opened_on"`
	ClosedOn          *time.Time  `json:"closed_on" gorm:"column:closed_on"`
	Status            string      `json:"status" gorm:"column:status"`
	Version           int         `json:"version" gorm:"column:version"`
}

type Terminal struct {
	ID              uuid.UUID   `json:"id" gorm:"column:id"`
	LocationID      uuid.UUID   `json:"location_id" gorm:"column:location_id"`
	Code            string      `json:"code" gorm:"column:code"`
	Name            string      `json:"name" gorm:"column:name"`
	TerminalType    string      `json:"terminal_type" gorm:"column:terminal_type"`
	SerialNo        *string     `json:"serial_no" gorm:"column:serial_no"`
	FiscalPermitNo  *string     `json:"fiscal_permit_no" gorm:"column:fiscal_permit_no"`
	FiscalMachineID *string     `json:"fiscal_machine_id" gorm:"column:fiscal_machine_id"`
	Status          string      `json:"status" gorm:"column:status"`
	AppVersion      *string     `json:"app_version" gorm:"column:app_version"`
	LastSeenAt      *time.Time  `json:"last_seen_at" gorm:"column:last_seen_at"`
	LastSyncAt      *time.Time  `json:"last_sync_at" gorm:"column:last_sync_at"`
	Settings        pgtype.JSON `json:"settings" gorm:"column:settings"`
	Version         int         `json:"version" gorm:"column:version"`
}

type DocumentSequence struct {
	ID          uuid.UUID  `json:"id" gorm:"column:id"`
	ScopeType   string     `json:"scope_type" gorm:"column:scope_type"`
	ScopeID     *uuid.UUID `json:"scope_id" gorm:"column:scope_id"`
	DocType     string     `json:"doc_type" gorm:"column:doc_type"`
	Prefix      string     `json:"prefix" gorm:"column:prefix"`
	Suffix      string     `json:"suffix" gorm:"column:suffix"`
	Padding     int        `json:"padding" gorm:"column:padding"`
	NextValue   int64      `json:"next_value" gorm:"column:next_value"`
	ResetPolicy string     `json:"reset_policy" gorm:"column:reset_policy"`
	Timezone    string     `json:"timezone" gorm:"column:timezone"`
	MaxValue    *int64     `json:"max_value" gorm:"column:max_value"`
	Version     int        `json:"version" gorm:"column:version"`
}

type SequenceBlock struct {
	ID         uuid.UUID `json:"id" gorm:"column:id"`
	SequenceID uuid.UUID `json:"sequence_id" gorm:"column:sequence_id"`
	TerminalID uuid.UUID `json:"terminal_id" gorm:"column:terminal_id"`
	RangeStart int64     `json:"range_start" gorm:"column:range_start"`
	RangeEnd   int64     `json:"range_end" gorm:"column:range_end"`
	LastUsed   *int64    `json:"last_used" gorm:"column:last_used"`
	Status     string    `json:"status" gorm:"column:status"`
	IssuedAt   time.Time `json:"issued_at" gorm:"column:issued_at"`
}
