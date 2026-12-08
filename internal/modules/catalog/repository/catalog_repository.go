package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/catalog/model"
	"golang-template-v3.2/internal/modules/catalog/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListProducts(tx *gorm.DB, f model.ProductFilter, visibleAt *uuid.UUID, p pagination.Params) ([]model.Product, error) {
	status, q := nullStr(f.Status), nullStr(f.Q)
	var out []model.Product
	return out, database.ScanAll(tx.Raw(script.ListProducts,
		status, status, f.CategoryID, f.CategoryID, f.BrandID, f.BrandID,
		q, q, q, q, visibleAt, visibleAt, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetProduct(tx *gorm.DB, id uuid.UUID) (*model.Product, error) {
	var p model.Product
	return &p, database.ScanOne(tx.Raw(script.GetProduct, id), &p, "product")
}

func (Repository) InsertProduct(tx *gorm.DB, in model.CreateProductRequest, hasVariants bool) (*model.Product, error) {
	var p model.Product
	return &p, database.ScanOne(tx.Raw(script.InsertProduct,
		in.OwnerOrgUnitID, in.Code, in.Name, in.ShortName, in.Description, in.CategoryID, in.BrandID,
		in.ProductType, in.InventoryMode, in.TrackingMode, in.BaseUomID, in.TaxCategoryID,
		in.IsWeighed, in.IsSellable, in.IsPurchasable, in.IsReturnable, in.AllowPriceOverride,
		in.AgeRestrictedMin, in.ShelfLifeDays, hasVariants, nullJSON(in.Attributes), textArrayOrNull(in.Tags),
		in.Status), &p, "product")
}

func (Repository) UpdateProduct(tx *gorm.DB, id uuid.UUID, in model.UpdateProductRequest) (*model.Product, error) {
	var p model.Product
	return &p, database.UpdateVersioned(tx, &p, "product", script.UpdateProduct, []any{
		in.Name, in.ShortName, in.Description, in.CategoryID, in.BrandID,
		in.IsSellable, in.IsPurchasable, in.IsReturnable, in.AllowPriceOverride,
		in.AgeRestrictedMin, in.ShelfLifeDays, nullJSON(in.Attributes), textArrayOrNull(in.Tags), in.Status,
		id, in.Version,
	}, script.ProductExists, id)
}

func (Repository) MarkHasVariants(tx *gorm.DB, productID uuid.UUID) error {
	return tx.Exec(script.MarkHasVariants, productID).Error
}

func (Repository) ListVariants(tx *gorm.DB, productID uuid.UUID) ([]model.Variant, error) {
	var out []model.Variant
	return out, database.ScanAll(tx.Raw(script.ListVariantsByProduct, productID), &out)
}

func (Repository) InsertVariant(tx *gorm.DB, productID uuid.UUID, in model.CreateVariantRequest) (*model.Variant, error) {
	var v model.Variant
	return &v, database.ScanOne(tx.Raw(script.InsertVariant,
		productID, in.SKU, in.Name, in.VariantLabel, in.IsDefault, in.WeightG, nullJSON(in.Attributes), in.SortOrder), &v, "variant")
}

func (Repository) ListBarcodesByProduct(tx *gorm.DB, productID uuid.UUID) ([]model.Barcode, error) {
	var out []model.Barcode
	return out, database.ScanAll(tx.Raw(script.ListBarcodesByProduct, productID), &out)
}

func (Repository) InsertBarcode(tx *gorm.DB, variantID uuid.UUID, in model.CreateBarcodeRequest) (*model.Barcode, error) {
	var b model.Barcode
	return &b, database.ScanOne(tx.Raw(script.InsertBarcode,
		variantID, in.UomID, in.Barcode, in.BarcodeType, in.IsPrimary), &b, "barcode")
}

func (Repository) ListUoms(tx *gorm.DB) ([]model.Uom, error) {
	var out []model.Uom
	return out, database.ScanAll(tx.Raw(script.ListUoms), &out)
}

func (Repository) ListCategories(tx *gorm.DB) ([]model.Category, error) {
	var out []model.Category
	return out, database.ScanAll(tx.Raw(script.ListCategories), &out)
}

func (Repository) ScanBarcode(tx *gorm.DB, locationID uuid.UUID, barcode string) (*model.ScanResult, error) {
	var r model.ScanResult
	return &r, database.ScanOne(tx.Raw(script.ScanBarcode, locationID, barcode), &r, "barcode")
}

func (Repository) ProductChanges(tx *gorm.DB, since int64, limit int) ([]model.Product, error) {
	var out []model.Product
	return out, database.ScanAll(tx.Raw(script.ProductChanges, since, limit), &out)
}

func (Repository) VariantChanges(tx *gorm.DB, since int64, limit int) ([]model.Variant, error) {
	var out []model.Variant
	return out, database.ScanAll(tx.Raw(script.VariantChanges, since, limit), &out)
}

func (Repository) BarcodeChanges(tx *gorm.DB, since int64, limit int) ([]model.Barcode, error) {
	var out []model.Barcode
	return out, database.ScanAll(tx.Raw(script.BarcodeChanges, since, limit), &out)
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}

// textArrayOrNull keeps "omitted" (nil -> SQL NULL) distinct from "empty" ([] -> '{}').
func textArrayOrNull(s []string) any {
	if s == nil {
		return nil
	}
	return pgtype.TextArray(s)
}
