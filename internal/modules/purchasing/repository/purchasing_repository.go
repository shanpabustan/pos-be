package repository

import (
	"encoding/json"
	"time"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/purchasing/model"
	"golang-template-v3.2/internal/modules/purchasing/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

// --------------------------------------------------------------- suppliers --

func (Repository) ListSuppliers(tx *gorm.DB, f model.SupplierFilter, p pagination.Params) ([]model.Supplier, error) {
	st, q := sqlx.Str(f.Status), sqlx.Str(f.Q)
	var out []model.Supplier
	return out, database.ScanAll(tx.Raw(script.ListSuppliers, st, st, q, q, q, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetSupplier(tx *gorm.DB, id uuid.UUID) (*model.Supplier, error) {
	var s model.Supplier
	return &s, database.ScanOne(tx.Raw(script.GetSupplier, id), &s, "supplier")
}

func (Repository) InsertSupplier(tx *gorm.DB, in model.CreateSupplierRequest) (*model.Supplier, error) {
	var s model.Supplier
	return &s, database.ScanOne(tx.Raw(script.InsertSupplier, in.OwnerOrgUnitID, in.Code, in.Name, in.LegalName, in.TaxID,
		in.CurrencyCode, in.PaymentTermsDays, in.LeadTimeDays, in.Email, in.Phone, sqlx.JSON(in.Address)), &s, "supplier")
}

func (Repository) UpdateSupplier(tx *gorm.DB, id uuid.UUID, in model.UpdateSupplierRequest) (*model.Supplier, error) {
	var s model.Supplier
	return &s, database.UpdateVersioned(tx, &s, "supplier", script.UpdateSupplier, []any{in.Name, in.PaymentTermsDays,
		in.LeadTimeDays, in.Email, in.Phone, sqlx.JSON(in.Address), in.Status, id, in.Version}, script.SupplierExists, id)
}

func (Repository) ListSupplierItems(tx *gorm.DB, f model.SupplierItemFilter, p pagination.Params) ([]model.SupplierItem, error) {
	var out []model.SupplierItem
	return out, database.ScanAll(tx.Raw(script.ListSupplierItems, f.SupplierID, f.SupplierID, f.VariantID, f.VariantID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) SetSupplierItem(tx *gorm.DB, in model.SetSupplierItemRequest, from time.Time) (*model.SupplierItem, error) {
	if err := tx.Exec(script.CloseSupplierItem, from, in.SupplierID, in.VariantID, in.PurchaseUomID, from, from).Error; err != nil {
		return nil, err
	}
	var it model.SupplierItem
	return &it, database.ScanOne(tx.Raw(script.InsertSupplierItem, in.SupplierID, in.VariantID, in.SupplierSKU, in.PurchaseUomID,
		in.Cost, in.CurrencyCode, in.LeadTimeDays, in.MOQ, in.PackMultiple, in.IsPreferred, from), &it, "supplier item")
}

// ---------------------------------------------------------- purchase orders --

func (Repository) ListPOs(tx *gorm.DB, f model.POFilter, p pagination.Params) ([]model.PurchaseOrder, error) {
	st := sqlx.Str(f.Status)
	var out []model.PurchaseOrder
	return out, database.ScanAll(tx.Raw(script.ListPOs, f.SupplierID, f.SupplierID, f.LocationID, f.LocationID, st, st,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetPO(tx *gorm.DB, id uuid.UUID) (*model.PurchaseOrder, error) {
	var po model.PurchaseOrder
	if err := database.ScanOne(tx.Raw(script.GetPO, id), &po, "purchase order"); err != nil {
		return nil, err
	}
	return &po, database.ScanAll(tx.Raw(script.POLines, id), &po.Lines)
}

func (Repository) CreatePO(tx *gorm.DB, in model.CreatePORequest) (uuid.UUID, error) {
	id, err := database.ScanID(tx.Raw(script.InsertPO, in.ShipToLocationID, in.SupplierID, in.CurrencyCode, in.FxRate,
		in.ExpectedAt, in.Notes), "purchase order")
	if err != nil {
		return id, err
	}
	for i, l := range in.Lines {
		if err := tx.Exec(script.InsertPOLine, id, i+1, l.VariantID, l.UomID, l.QtyOrdered, l.UnitCost, l.SupplierSKU).Error; err != nil {
			return id, err
		}
	}
	return id, nil
}

func (Repository) Call(tx *gorm.DB, sql string, args ...any) error {
	_, err := database.ScanID(tx.Raw(sql, args...), "document")
	return err
}

// ApprovalThreshold returns the tenant's purchasing.approval_threshold (nil if unset).
func (Repository) ApprovalThreshold(tx *gorm.DB) (*decimal.Decimal, error) {
	var r struct {
		Threshold decimal.NullDecimal `gorm:"column:threshold"`
	}
	res := tx.Raw(script.ApprovalThreshold).Scan(&r)
	if res.Error != nil || res.RowsAffected == 0 || !r.Threshold.Valid {
		return nil, res.Error
	}
	return &r.Threshold.Decimal, nil
}

// ----------------------------------------------------------- goods receipts --

func (Repository) ListReceipts(tx *gorm.DB, f model.POFilter, p pagination.Params) ([]model.GoodsReceipt, error) {
	st := sqlx.Str(f.Status)
	var out []model.GoodsReceipt
	return out, database.ScanAll(tx.Raw(script.ListReceipts, f.SupplierID, f.SupplierID, f.LocationID, f.LocationID, st, st,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetReceipt(tx *gorm.DB, id uuid.UUID) (*model.GoodsReceipt, error) {
	var r model.GoodsReceipt
	if err := database.ScanOne(tx.Raw(script.GetReceipt, id), &r, "goods receipt"); err != nil {
		return nil, err
	}
	return &r, database.ScanAll(tx.Raw(script.ReceiptLines, id), &r.Lines)
}

func (Repository) CreateReceipt(tx *gorm.DB, in model.CreateReceiptRequest) (uuid.UUID, error) {
	id, err := database.ScanID(tx.Raw(script.InsertReceipt, in.POID, in.LocationID, in.SupplierID, in.CurrencyCode, in.FxRate,
		in.SupplierRef, in.Notes), "goods receipt")
	if err != nil {
		return id, err
	}
	for i, l := range in.Lines {
		var serials any
		if len(l.SerialNos) > 0 {
			serials = pgtype.TextArray(l.SerialNos)
		}
		if err := tx.Exec(script.InsertReceiptLine, id, i+1, l.POLineID, l.VariantID, l.UomID, l.Qty, l.UnitCost,
			l.LandedCost, l.LotNo, l.ExpiryDate, l.ManufacturedOn, serials).Error; err != nil {
			return id, err
		}
	}
	return id, nil
}

// --------------------------------------------------------- supplier returns --

func (Repository) GetSupplierReturn(tx *gorm.DB, id uuid.UUID) (*model.SupplierReturn, error) {
	var r model.SupplierReturn
	if err := database.ScanOne(tx.Raw(script.GetSupplierReturn, id), &r, "supplier return"); err != nil {
		return nil, err
	}
	return &r, database.ScanAll(tx.Raw(script.SupplierReturnLines, id), &r.Lines)
}

func (Repository) CreateSupplierReturn(tx *gorm.DB, in model.CreateSupplierReturnRequest) (uuid.UUID, error) {
	id, err := database.ScanID(tx.Raw(script.InsertSupplierReturn, in.SupplierID, in.LocationID, in.ReceiptID, in.Reason), "supplier return")
	if err != nil {
		return id, err
	}
	for i, l := range in.Lines {
		if err := tx.Exec(script.InsertSupplierReturnLine, id, i+1, l.VariantID, l.LotID, l.SerialID, l.Qty, l.UnitCost).Error; err != nil {
			return id, err
		}
	}
	return id, nil
}

// ------------------------------------------------------------------- other --

func (Repository) SuggestOrders(tx *gorm.DB, locationID uuid.UUID) (*model.SuggestResult, error) {
	var r struct {
		Result string `gorm:"column:result"`
	}
	if err := database.ScanOne(tx.Raw(script.SuggestOrders, locationID), &r, "result"); err != nil {
		return nil, err
	}
	out := model.SuggestResult{PurchaseOrders: []uuid.UUID{}, Transfers: []uuid.UUID{}}
	return &out, json.Unmarshal([]byte(r.Result), &out)
}

func (Repository) ListIntercompany(tx *gorm.DB, f model.ICFilter, p pagination.Params) ([]model.IntercompanyDoc, error) {
	var out []model.IntercompanyDoc
	return out, database.ScanAll(tx.Raw(script.ListIntercompany, f.TransferID, f.TransferID, f.LegalEntityID, f.LegalEntityID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) RoyaltyBasis(tx *gorm.DB, f model.RoyaltyFilter, p pagination.Params) ([]model.RoyaltyBasis, error) {
	var out []model.RoyaltyBasis
	return out, database.ScanAll(tx.Raw(script.RoyaltyBasis, f.LegalEntityID, f.LegalEntityID, sqlx.Str(f.From), sqlx.Str(f.To),
		p.FetchLimit(), p.Offset()), &out)
}
