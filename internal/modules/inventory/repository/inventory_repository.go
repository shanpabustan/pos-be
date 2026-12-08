package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/inventory/model"
	"golang-template-v3.2/internal/modules/inventory/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListBalances(tx *gorm.DB, f model.BalanceFilter, p pagination.Params) ([]model.Balance, error) {
	var out []model.Balance
	return out, database.ScanAll(tx.Raw(script.ListBalances, f.LocationID, f.LocationID, f.VariantID, f.VariantID,
		f.NonZero, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) ListMovements(tx *gorm.DB, f model.MovementFilter, p pagination.Params) ([]model.Movement, error) {
	mt := sqlx.Str(f.MovementType)
	var out []model.Movement
	return out, database.ScanAll(tx.Raw(script.ListMovements, f.LocationID, f.LocationID, f.VariantID, f.VariantID,
		mt, mt, sqlx.Str(f.From), sqlx.Str(f.To), p.FetchLimit(), p.Offset()), &out)
}

// ------------------------------------------------------------ master data --

func (Repository) ListReasonCodes(tx *gorm.DB) ([]model.ReasonCode, error) {
	var out []model.ReasonCode
	return out, database.ScanAll(tx.Raw(script.ListReasonCodes), &out)
}

func (Repository) InsertReasonCode(tx *gorm.DB, in model.CreateReasonCodeRequest) (*model.ReasonCode, error) {
	var r model.ReasonCode
	return &r, database.ScanOne(tx.Raw(script.InsertReasonCode, in.Code, in.Name, in.Direction, in.GLAccountHint), &r, "reason code")
}

func (Repository) ListLots(tx *gorm.DB, variantID uuid.UUID) ([]model.Lot, error) {
	var out []model.Lot
	return out, database.ScanAll(tx.Raw(script.ListLots, variantID), &out)
}

func (Repository) InsertLot(tx *gorm.DB, in model.CreateLotRequest) (*model.Lot, error) {
	var l model.Lot
	return &l, database.ScanOne(tx.Raw(script.InsertLot, in.VariantID, in.LotNo, in.ExpiryDate, in.ManufacturedOn,
		in.UnitCost, in.CurrencyCode), &l, "lot")
}

func (Repository) SetLotStatus(tx *gorm.DB, id uuid.UUID, in model.SetLotStatusRequest) (*model.Lot, error) {
	var l model.Lot
	return &l, database.UpdateVersioned(tx, &l, "lot", script.SetLotStatus, []any{in.Status, id, in.Version}, script.LotExists, id)
}

func (Repository) ListSerials(tx *gorm.DB, f model.SerialFilter, p pagination.Params) ([]model.Serial, error) {
	st := sqlx.Str(f.Status)
	var out []model.Serial
	return out, database.ScanAll(tx.Raw(script.ListSerials, f.VariantID, st, st, f.LocationID, f.LocationID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) RegisterSerials(tx *gorm.DB, in model.RegisterSerialsRequest) ([]model.Serial, error) {
	var out []model.Serial
	return out, database.ScanAll(tx.Raw(script.InsertSerials, in.VariantID, in.LotID, pgtype.TextArray(in.SerialNos)), &out)
}

// ------------------------------------------------------------ adjustments --

func (Repository) ListAdjustments(tx *gorm.DB, f model.DocFilter, p pagination.Params) ([]model.Adjustment, error) {
	st := sqlx.Str(f.Status)
	var out []model.Adjustment
	return out, database.ScanAll(tx.Raw(script.ListAdjustments, f.LocationID, f.LocationID, st, st, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetAdjustment(tx *gorm.DB, id uuid.UUID) (*model.Adjustment, error) {
	var a model.Adjustment
	if err := database.ScanOne(tx.Raw(script.GetAdjustment, id), &a, "stock adjustment"); err != nil {
		return nil, err
	}
	return &a, database.ScanAll(tx.Raw(script.AdjustmentLines, id), &a.Lines)
}

func (Repository) CreateAdjustment(tx *gorm.DB, in model.CreateAdjustmentRequest) (uuid.UUID, error) {
	id, err := database.ScanID(tx.Raw(script.InsertAdjustment, in.LocationID, in.ReasonCodeID, in.Notes), "stock adjustment")
	if err != nil {
		return id, err
	}
	for i, l := range in.Lines {
		if l.Qty.IsZero() {
			return id, apperror.BadRequest("line quantities must not be zero")
		}
		if err := tx.Exec(script.InsertAdjustmentLine, id, i+1, l.VariantID, l.LotID, l.SerialID, l.Qty,
			l.UnitCost, l.ReasonCodeID, l.Notes).Error; err != nil {
			return id, err
		}
	}
	return id, nil
}

// Call runs a document function that returns the document id.
func (Repository) Call(tx *gorm.DB, sql string, args ...any) error {
	_, err := database.ScanID(tx.Raw(sql, args...), "document")
	return err
}

// -------------------------------------------------------------- transfers --

func (Repository) ListTransfers(tx *gorm.DB, f model.DocFilter, p pagination.Params) ([]model.Transfer, error) {
	st := sqlx.Str(f.Status)
	var out []model.Transfer
	return out, database.ScanAll(tx.Raw(script.ListTransfers, f.LocationID, f.LocationID, f.LocationID, st, st,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetTransfer(tx *gorm.DB, id uuid.UUID) (*model.Transfer, error) {
	var t model.Transfer
	if err := database.ScanOne(tx.Raw(script.GetTransfer, id), &t, "stock transfer"); err != nil {
		return nil, err
	}
	return &t, database.ScanAll(tx.Raw(script.TransferLines, id), &t.Lines)
}

func (Repository) CreateTransfer(tx *gorm.DB, in model.CreateTransferRequest) (uuid.UUID, error) {
	id, err := database.ScanID(tx.Raw(script.InsertTransfer, in.SourceLocationID, in.DestLocationID, in.ExpectedAt, in.Notes), "stock transfer")
	if err != nil {
		return id, err
	}
	for i, l := range in.Lines {
		if err := tx.Exec(script.InsertTransferLine, id, i+1, l.VariantID, l.LotID, l.SerialID, l.QtyRequested).Error; err != nil {
			return id, err
		}
	}
	return id, nil
}

// ----------------------------------------------------------------- counts --

func (Repository) ListCounts(tx *gorm.DB, f model.DocFilter, p pagination.Params) ([]model.Count, error) {
	st := sqlx.Str(f.Status)
	var out []model.Count
	return out, database.ScanAll(tx.Raw(script.ListCounts, f.LocationID, f.LocationID, st, st, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetCount(tx *gorm.DB, id uuid.UUID) (*model.Count, error) {
	var c model.Count
	if err := database.ScanOne(tx.Raw(script.GetCount, id), &c, "stock count"); err != nil {
		return nil, err
	}
	return &c, database.ScanAll(tx.Raw(script.CountLines, id), &c.Lines)
}

func (Repository) CreateCount(tx *gorm.DB, in model.CreateCountRequest) (uuid.UUID, error) {
	id, err := database.ScanID(tx.Raw(script.InsertCount, in.LocationID, in.CountType, in.CategoryID, in.Notes), "stock count")
	if err != nil {
		return id, err
	}
	if len(in.VariantIDs) > 0 {
		ids := make(pgtype.TextArray, len(in.VariantIDs))
		for i, v := range in.VariantIDs {
			ids[i] = v.String()
		}
		if err := tx.Exec(script.InsertCountVariants, id, ids).Error; err != nil {
			return id, err
		}
	}
	return id, nil
}

func (Repository) EnterCount(tx *gorm.DB, countID uuid.UUID, e model.CountEntry) error {
	if e.LineID != nil {
		res := tx.Exec(script.UpdateCountEntryByLine, e.CountedQty, e.Notes, *e.LineID, countID)
		if res.Error == nil && res.RowsAffected == 0 {
			return apperror.NotFound("count line")
		}
		return res.Error
	}
	return tx.Exec(script.UpsertCountEntry, e.VariantID, e.LotID, e.VariantID, e.LotID, e.CountedQty, e.Notes, countID).Error
}

// ----------------------------------------------------------- reservations --

func (Repository) ListReservations(tx *gorm.DB, f model.ReservationFilter, p pagination.Params) ([]model.Reservation, error) {
	st, sdt := sqlx.Str(f.Status), sqlx.Str(f.SourceDocType)
	var out []model.Reservation
	return out, database.ScanAll(tx.Raw(script.ListReservations, f.LocationID, f.LocationID, st, st, sdt, sdt,
		f.SourceDocID, f.SourceDocID, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) Reserve(tx *gorm.DB, in model.ReserveRequest) (*model.Reservation, error) {
	var r model.Reservation
	return &r, database.ScanOne(tx.Raw(script.Reserve, in.LocationID, in.VariantID, in.Qty, in.ExpiresAt,
		in.SourceDocType, in.SourceDocID), &r, "reservation")
}

func (Repository) Release(tx *gorm.DB, id uuid.UUID, status string) (*model.Reservation, error) {
	var r model.Reservation
	return &r, database.ScanOne(tx.Raw(script.Release, id, status), &r, "reservation")
}

// ---------------------------------------------------------- replenishment --

func (Repository) ListRules(tx *gorm.DB, f model.RuleFilter, p pagination.Params) ([]model.ReplenishmentRule, error) {
	var out []model.ReplenishmentRule
	return out, database.ScanAll(tx.Raw(script.ListRules, f.OrgUnitID, f.OrgUnitID, f.VariantID, f.VariantID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) UpsertRule(tx *gorm.DB, in model.UpsertRuleRequest) (*model.ReplenishmentRule, error) {
	var r model.ReplenishmentRule
	return &r, database.ScanOne(tx.Raw(script.UpsertRule, in.OrgUnitID, in.VariantID, in.MinQty, in.MaxQty,
		in.ReorderPoint, in.ReorderQty, in.SafetyStock, in.ReviewCycleDays, in.LeadTimeDays,
		in.PreferredSupplierID, in.SourceLocationID, in.IsActive), &r, "replenishment rule")
}

func (Repository) ReplenishmentStatus(tx *gorm.DB, locationID uuid.UUID) ([]model.ReplenishmentStatus, error) {
	var out []model.ReplenishmentStatus
	return out, database.ScanAll(tx.Raw(script.ReplenishmentStatus, locationID), &out)
}

func (Repository) ExpiringLots(tx *gorm.DB, q model.ExpiringQuery, p pagination.Params) ([]model.ExpiringLot, error) {
	var out []model.ExpiringLot
	return out, database.ScanAll(tx.Raw(script.ExpiringLots, q.LocationID, q.LocationID, q.Days,
		p.FetchLimit(), p.Offset()), &out)
}

// LinesJSON encodes per-line quantities for ship/receive functions (nil => SQL NULL).
func LinesJSON(lines []model.LineQty) (any, error) {
	if lines == nil {
		return nil, nil
	}
	type row struct {
		LineID uuid.UUID       `json:"line_id"`
		Qty    decimal.Decimal `json:"qty"`
	}
	rows := make([]row, len(lines))
	for i, l := range lines {
		rows[i] = row{l.LineID, l.Qty}
	}
	return sqlx.Marshal(rows)
}
