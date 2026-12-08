package repository

import (
	"time"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/pricing/model"
	"golang-template-v3.2/internal/modules/pricing/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListPriceLists(tx *gorm.DB, status *string) ([]model.PriceList, error) {
	var out []model.PriceList
	return out, database.ScanAll(tx.Raw(script.ListPriceLists, status, status), &out)
}

func (Repository) GetPriceList(tx *gorm.DB, id uuid.UUID) (*model.PriceList, error) {
	var pl model.PriceList
	return &pl, database.ScanOne(tx.Raw(script.GetPriceList, id), &pl, "price list")
}

func (Repository) InsertPriceList(tx *gorm.DB, in model.CreatePriceListRequest) (*model.PriceList, error) {
	var pl model.PriceList
	return &pl, database.ScanOne(tx.Raw(script.InsertPriceList,
		in.OwnerOrgUnitID, in.Code, in.Name, in.ListType, in.CurrencyCode,
		in.PricesIncludeTax, in.ValidFrom, in.ValidTo, in.Status), &pl, "price list")
}

func (Repository) ListAssignments(tx *gorm.DB, priceListID uuid.UUID) ([]model.Assignment, error) {
	var out []model.Assignment
	return out, database.ScanAll(tx.Raw(script.ListAssignments, priceListID), &out)
}

func (Repository) InsertAssignment(tx *gorm.DB, priceListID uuid.UUID, in model.CreateAssignmentRequest) (*model.Assignment, error) {
	var a model.Assignment
	return &a, database.ScanOne(tx.Raw(script.InsertAssignment,
		priceListID, in.OrgUnitID, in.Channel, in.CustomerGroupID, in.Priority, in.ValidFrom, in.ValidTo), &a, "assignment")
}

func (Repository) ListItems(tx *gorm.DB, priceListID uuid.UUID, variantID *uuid.UUID, currentOnly bool, p pagination.Params) ([]model.PriceItem, error) {
	var out []model.PriceItem
	return out, database.ScanAll(tx.Raw(script.ListItems,
		priceListID, variantID, variantID, currentOnly, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) LockPriceList(tx *gorm.DB, id uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.LockPriceList, id), "price list")
	return err
}

func (Repository) ClosePriceItem(tx *gorm.DB, priceListID, variantID, uomID uuid.UUID, minQty decimal.Decimal, at time.Time) error {
	return tx.Exec(script.ClosePriceItem, at, priceListID, variantID, uomID, minQty, at, at).Error
}

func (Repository) InsertPriceItem(tx *gorm.DB, priceListID, variantID, uomID uuid.UUID, minQty, price decimal.Decimal, from time.Time) (*model.PriceItem, error) {
	var it model.PriceItem
	return &it, database.ScanOne(tx.Raw(script.InsertPriceItem, priceListID, variantID, uomID, minQty, price, from), &it, "price item")
}

func (Repository) ResolvePrice(tx *gorm.DB, locationID, variantID, uomID uuid.UUID, qty decimal.Decimal,
	channel string, customerGroupID *uuid.UUID, currency *string, at time.Time) (*model.ResolvedPrice, error) {
	var r model.ResolvedPrice
	res := tx.Raw(script.ResolvePrice, locationID, variantID, uomID, qty, channel, customerGroupID, currency, at).Scan(&r)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, apperror.NotFound("active price for this item at this location")
	}
	return &r, nil
}

func (Repository) ListDiscountTypes(tx *gorm.DB) ([]model.DiscountType, error) {
	var out []model.DiscountType
	return out, database.ScanAll(tx.Raw(script.ListDiscountTypes), &out)
}

func (Repository) ListPromotions(tx *gorm.DB, activeOnly bool) ([]model.Promotion, error) {
	var out []model.Promotion
	return out, database.ScanAll(tx.Raw(script.ListPromotions, activeOnly), &out)
}
