package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/org/model"
	"golang-template-v3.2/internal/modules/org/script"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

// ------------------------------------------------------------- org units --

func (Repository) ListOrgUnits(tx *gorm.DB, status *string) ([]model.OrgUnit, error) {
	var out []model.OrgUnit
	return out, database.ScanAll(tx.Raw(script.ListOrgUnits, status, status), &out)
}

func (Repository) ListSubtree(tx *gorm.DB, rootID uuid.UUID) ([]model.OrgUnit, error) {
	var out []model.OrgUnit
	return out, database.ScanAll(tx.Raw(script.ListOrgSubtree, rootID), &out)
}

func (Repository) GetOrgUnit(tx *gorm.DB, id uuid.UUID) (*model.OrgUnit, error) {
	var u model.OrgUnit
	return &u, database.ScanOne(tx.Raw(script.GetOrgUnit, id), &u, "org unit")
}

func (Repository) InsertOrgUnit(tx *gorm.DB, parentID uuid.UUID, unitType, code, name string, ownership *string, attrs []byte) (*model.OrgUnit, error) {
	var u model.OrgUnit
	return &u, database.ScanOne(tx.Raw(script.InsertOrgUnit, parentID, unitType, code, name, ownership, nullJSON(attrs)), &u, "org unit")
}

func (Repository) UpdateOrgUnit(tx *gorm.DB, id uuid.UUID, in model.UpdateOrgUnitRequest) (*model.OrgUnit, error) {
	var u model.OrgUnit
	return &u, database.UpdateVersioned(tx, &u, "org unit",
		script.UpdateOrgUnit, []any{in.Name, in.Status, in.OwnershipType, nullJSON(in.Attributes), id, in.Version},
		script.OrgUnitExists, id)
}

func (Repository) MoveOrgUnit(tx *gorm.DB, id, parentID uuid.UUID, version int) (*model.OrgUnit, error) {
	var u model.OrgUnit
	return &u, database.UpdateVersioned(tx, &u, "org unit",
		script.MoveOrgUnit, []any{parentID, id, version}, script.OrgUnitExists, id)
}

// --------------------------------------------------------- legal entities --

func (Repository) InsertLegalEntity(tx *gorm.DB, orgUnitID uuid.UUID, in model.CreateLegalEntityRequest) (*model.LegalEntity, error) {
	var le model.LegalEntity
	return &le, database.ScanOne(tx.Raw(script.InsertLegalEntity,
		orgUnitID, in.RegisteredName, in.TradeName, in.TaxID, in.IsVATRegistered,
		in.CountryCode, in.FunctionalCurrency, nullJSON(in.Address)), &le, "legal entity")
}

func (Repository) ListLegalEntities(tx *gorm.DB) ([]model.LegalEntity, error) {
	var out []model.LegalEntity
	return out, database.ScanAll(tx.Raw(script.ListLegalEntities), &out)
}

// -------------------------------------------------------------- locations --

func (Repository) ListLocations(tx *gorm.DB, f model.LocationFilter, p pagination.Params) ([]model.Location, error) {
	status, ltype, q := nullStr(f.Status), nullStr(f.LocationType), nullStr(f.Q)
	var out []model.Location
	return out, database.ScanAll(tx.Raw(script.ListLocations,
		status, status, ltype, ltype, q, q, q, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetLocation(tx *gorm.DB, id uuid.UUID) (*model.Location, error) {
	var l model.Location
	return &l, database.ScanOne(tx.Raw(script.GetLocation, id), &l, "location")
}

func (Repository) InsertLocation(tx *gorm.DB, orgUnitID uuid.UUID, in model.CreateLocationRequest) (*model.Location, error) {
	var l model.Location
	return &l, database.ScanOne(tx.Raw(script.InsertLocation,
		orgUnitID, in.Code, in.Name, in.LocationType, in.Timezone, in.CurrencyCode,
		in.IsSellable, in.IsStockHolding, nullJSON(in.Address), in.OpenedOn), &l, "location")
}

func (Repository) UpdateLocation(tx *gorm.DB, id uuid.UUID, in model.UpdateLocationRequest) (*model.Location, error) {
	var l model.Location
	return &l, database.UpdateVersioned(tx, &l, "location",
		script.UpdateLocation, []any{in.Name, in.Status, in.IsSellable, in.IsStockHolding,
			in.TaxJurisdictionID, nullJSON(in.Address), id, in.Version},
		script.LocationExists, id)
}

// -------------------------------------------------------------- terminals --

func (Repository) ListTerminals(tx *gorm.DB, locationID uuid.UUID) ([]model.Terminal, error) {
	var out []model.Terminal
	return out, database.ScanAll(tx.Raw(script.ListTerminals, locationID), &out)
}

func (Repository) GetTerminal(tx *gorm.DB, id uuid.UUID) (*model.Terminal, error) {
	var t model.Terminal
	return &t, database.ScanOne(tx.Raw(script.GetTerminal, id), &t, "terminal")
}

func (Repository) InsertTerminal(tx *gorm.DB, locationID uuid.UUID, in model.CreateTerminalRequest) (*model.Terminal, error) {
	var t model.Terminal
	return &t, database.ScanOne(tx.Raw(script.InsertTerminal,
		locationID, in.Code, in.Name, in.TerminalType, in.SerialNo, in.FiscalPermitNo, in.FiscalMachineID), &t, "terminal")
}

func (Repository) EnsureTerminalSequences(tx *gorm.DB, terminalID uuid.UUID) error {
	return tx.Exec(script.EnsureTerminalSequences, terminalID).Error
}

func (Repository) UpdateTerminal(tx *gorm.DB, id uuid.UUID, in model.UpdateTerminalRequest) (*model.Terminal, error) {
	var t model.Terminal
	return &t, database.UpdateVersioned(tx, &t, "terminal",
		script.UpdateTerminal, []any{in.Name, in.Status, in.FiscalPermitNo, in.FiscalMachineID,
			nullJSON(in.Settings), id, in.Version},
		script.TerminalExists, id)
}

// ----------------------------------------------------- document numbering --

func (Repository) ListSequences(tx *gorm.DB) ([]model.DocumentSequence, error) {
	var out []model.DocumentSequence
	return out, database.ScanAll(tx.Raw(script.ListSequences), &out)
}

func (Repository) InsertSequence(tx *gorm.DB, in model.CreateSequenceRequest) (*model.DocumentSequence, error) {
	var s model.DocumentSequence
	return &s, database.ScanOne(tx.Raw(script.InsertSequence,
		in.ScopeType, in.ScopeID, in.DocType, in.Prefix, in.Suffix, in.Padding, in.NextValue,
		in.ResetPolicy, in.Timezone, in.MaxValue), &s, "document sequence")
}

func (Repository) NextDocumentNumber(tx *gorm.DB, sequenceID uuid.UUID) (string, error) {
	var docNo string
	return docNo, database.ScanOne(tx.Raw(script.NextDocumentNumber, sequenceID), &docNo, "document sequence")
}

func (Repository) ReserveBlock(tx *gorm.DB, sequenceID, terminalID uuid.UUID, size int) (*model.SequenceBlock, error) {
	var b model.SequenceBlock
	return &b, database.ScanOne(tx.Raw(script.ReserveSequenceBlock, sequenceID, terminalID, size), &b, "sequence block")
}

func (Repository) ListBlocks(tx *gorm.DB, terminalID uuid.UUID, status *string) ([]model.SequenceBlock, error) {
	var out []model.SequenceBlock
	return out, database.ScanAll(tx.Raw(script.ListBlocksForTerminal, terminalID, status, status), &out)
}

// ---------------------------------------------------------------- helpers --

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// nullJSON sends SQL NULL for an omitted jsonb field so COALESCE keeps the
// current value (or the column default on insert).
func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}
