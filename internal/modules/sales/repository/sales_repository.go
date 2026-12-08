package repository

import (
	"encoding/json"
	"golang-template-v3.2/internal/shared/pgtype"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/sales/model"
	"golang-template-v3.2/internal/modules/sales/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

type textRow struct {
	Result string `gorm:"column:result"`
}

// callJSON runs a jsonb-returning function and decodes the result into out.
func callJSON(tx *gorm.DB, sql string, out any, args ...any) error {
	var r textRow
	if err := database.ScanOne(tx.Raw(sql, args...), &r, "result"); err != nil {
		return err
	}
	return json.Unmarshal([]byte(r.Result), out)
}

// --------------------------------------------------------------- tenders --

func (Repository) ListTenders(tx *gorm.DB) ([]model.TenderType, error) {
	var out []model.TenderType
	return out, database.ScanAll(tx.Raw(script.ListTenders), &out)
}

func (Repository) EffectiveTenders(tx *gorm.DB, locationID uuid.UUID) ([]model.TenderType, error) {
	var out []model.TenderType
	return out, database.ScanAll(tx.Raw(script.EffectiveTenders, locationID), &out)
}

func (Repository) InsertTender(tx *gorm.DB, in model.CreateTenderRequest) (*model.TenderType, error) {
	var t model.TenderType
	return &t, database.ScanOne(tx.Raw(script.InsertTender, in.Code, in.Name, in.Kind, in.CurrencyCode,
		in.RequiresReference, in.OpensDrawer, in.AllowsChange, in.IsForeignCurrency, in.SortOrder), &t, "tender type")
}

func (Repository) SetLocationTender(tx *gorm.DB, in model.SetLocationTenderRequest) error {
	_, err := database.ScanID(tx.Raw(script.UpsertLocationTender, in.OrgUnitID, in.TenderTypeID, in.IsEnabled, in.SortOrder), "location tender")
	return err
}

func (Repository) TerminalLocation(tx *gorm.DB, terminalID uuid.UUID) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.TerminalLocation, terminalID), "terminal")
}

// ---------------------------------------------------------- cash sessions --

func (Repository) ListSessions(tx *gorm.DB, f model.SessionFilter, p pagination.Params) ([]model.CashSession, error) {
	st := sqlx.Str(f.Status)
	var out []model.CashSession
	return out, database.ScanAll(tx.Raw(script.ListSessions, f.TerminalID, f.TerminalID, f.LocationID, f.LocationID,
		st, st, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetSession(tx *gorm.DB, id uuid.UUID) (*model.CashSession, error) {
	var s model.CashSession
	if err := database.ScanOne(tx.Raw(script.GetSession, id), &s, "cash session"); err != nil {
		return nil, err
	}
	return &s, database.ScanAll(tx.Raw(script.SessionMovements, id), &s.Movements)
}

func (Repository) OpenSession(tx *gorm.DB, in model.OpenSessionRequest) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.OpenSession, in.TerminalID, in.OpeningFloat, in.Notes), "cash session")
}

func (Repository) CashOperation(tx *gorm.DB, id uuid.UUID, in model.CashOperationRequest) error {
	_, err := database.ScanID(tx.Raw(script.CashOp, id, in.Type, in.Amount, in.Reason, in.CurrencyCode), "cash movement")
	return err
}

func (Repository) CloseSession(tx *gorm.DB, id uuid.UUID, in model.CloseSessionRequest) error {
	var counts any
	if len(in.Counts) > 0 {
		b, err := json.Marshal(in.Counts)
		if err != nil {
			return err
		}
		counts = string(b)
	}
	_, err := database.ScanID(tx.Raw(script.CloseSession, id, in.CountedCash, counts, in.Notes), "cash session")
	return err
}

// ------------------------------------------------------------------ sales --

func (Repository) PostSale(tx *gorm.DB, payload []byte) (*model.SaleResult, error) {
	var r model.SaleResult
	return &r, callJSON(tx, script.PostSale, &r, string(payload))
}

func (Repository) PostReturn(tx *gorm.DB, payload []byte) (*model.ReturnResult, error) {
	var r model.ReturnResult
	return &r, callJSON(tx, script.PostReturn, &r, string(payload))
}

func (Repository) VoidSale(tx *gorm.DB, id uuid.UUID, businessDate, reason string) error {
	_, err := database.ScanID(tx.Raw(script.VoidSale, id, businessDate, reason), "sale")
	return err
}

// SaleDate returns the business_date (partition key) of a sale id.
func (Repository) SaleDate(tx *gorm.DB, id uuid.UUID) (string, error) {
	var r textRow
	return r.Result, database.ScanOne(tx.Raw(script.SaleDate, id), &r, "sale")
}

func (Repository) ListSales(tx *gorm.DB, f model.SaleFilter, p pagination.Params) ([]model.Sale, error) {
	st, dn := sqlx.Str(f.Status), sqlx.Str(f.DocNo)
	var out []model.Sale
	return out, database.ScanAll(tx.Raw(script.ListSales, sqlx.Str(f.From), sqlx.Str(f.To),
		f.LocationID, f.LocationID, f.TerminalID, f.TerminalID, f.CustomerID, f.CustomerID, st, st, dn, dn,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetSale(tx *gorm.DB, businessDate string, id uuid.UUID) (*model.Sale, error) {
	var s model.Sale
	if err := database.ScanOne(tx.Raw(script.GetSale, businessDate, id), &s, "sale"); err != nil {
		return nil, err
	}
	for _, q := range []struct {
		sql string
		dst any
	}{
		{script.SaleLines, &s.Lines}, {script.SaleDiscounts, &s.Discounts},
		{script.SaleTaxes, &s.Taxes}, {script.SalePayments, &s.Payments},
	} {
		if err := database.ScanAll(tx.Raw(q.sql, businessDate, id), q.dst); err != nil {
			return nil, err
		}
	}
	return &s, nil
}

func (Repository) GetReturn(tx *gorm.DB, id uuid.UUID) (*model.Return, error) {
	var r model.Return
	if err := database.ScanOne(tx.Raw(script.GetReturn, id), &r, "return"); err != nil {
		return nil, err
	}
	return &r, database.ScanAll(tx.Raw(script.ReturnLines, id), &r.Lines)
}

func (Repository) ListReturns(tx *gorm.DB, saleID, locationID *uuid.UUID, p pagination.Params) ([]model.Return, error) {
	var out []model.Return
	return out, database.ScanAll(tx.Raw(script.ListReturns, saleID, saleID, locationID, locationID,
		p.FetchLimit(), p.Offset()), &out)
}

// -------------------------------------------------------- sync and fiscal --

func (Repository) SyncBatch(tx *gorm.DB, in model.SyncRequest) (*model.SyncBatch, error) {
	sales, err := json.Marshal(in.Sales)
	if err != nil {
		return nil, err
	}
	var b model.SyncBatch
	return &b, database.ScanOne(tx.Raw(script.SyncBatch, in.TerminalID, in.BatchID, string(sales)), &b, "sync batch")
}

func (Repository) FiscalCounters(tx *gorm.DB, terminalID uuid.UUID) (*model.FiscalCounters, error) {
	var c model.FiscalCounters
	return &c, database.ScanOne(tx.Raw(script.FiscalCounters, terminalID), &c, "fiscal counters")
}

func (Repository) GenerateReading(tx *gorm.DB, kind string, terminalID uuid.UUID, businessDate string, sessionID *uuid.UUID) (*model.Reading, error) {
	var r model.Reading
	return &r, database.ScanOne(tx.Raw(script.GenerateReading, kind, terminalID, businessDate, sessionID), &r, "reading")
}

func (Repository) ListReadings(tx *gorm.DB, f model.ReadingFilter, p pagination.Params) ([]model.Reading, error) {
	rt := sqlx.Str(f.ReadingType)
	var out []model.Reading
	return out, database.ScanAll(tx.Raw(script.ListReadings, f.TerminalID, f.TerminalID, rt, rt,
		sqlx.Str(f.From), sqlx.Str(f.To), p.FetchLimit(), p.Offset()), &out)
}

// CountCashiers counts distinct, non-support members among ids.
func (Repository) CountCashiers(tx *gorm.DB, ids []string) (int, error) {
	var n int
	return n, tx.Raw(script.CountCashiers, pgtype.TextArray(ids)).Row().Scan(&n)
}
