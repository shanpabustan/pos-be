package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/catalog/model"
	"golang-template-v3.2/internal/modules/catalog/script"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SiteRepository: site products (assortments), availability feed, tax categories.
type SiteRepository struct{}

func NewSite() SiteRepository { return SiteRepository{} }

func (SiteRepository) LocationOrgUnit(tx *gorm.DB, locationID uuid.UUID) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.LocationOrgUnit, locationID), "location")
}

func (SiteRepository) OrgUnitExists(tx *gorm.DB, id uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.OrgUnitExists, id), "org unit")
	return err
}

func (SiteRepository) SiteProducts(tx *gorm.DB, locationID uuid.UUID, f model.SiteProductFilter, p pagination.Params) ([]model.SiteProduct, error) {
	var q any
	if f.Q != "" {
		q = f.Q
	}
	var out []model.SiteProduct
	return out, tx.Raw(script.SiteProducts, locationID, q, q, q, f.CategoryID, f.CategoryID,
		f.AvailableOnly, f.OverridesOnly, p.FetchLimit(), p.Offset()).Scan(&out).Error
}

func (SiteRepository) UpsertAssortment(tx *gorm.DB, orgUnitID uuid.UUID, it model.AssortmentItem) error {
	_, err := database.ScanID(tx.Raw(script.UpsertAssortment, orgUnitID, it.IsRanged, it.IsSellable, it.IsPurchasable,
		it.DisplayName, it.SortOrder, it.VariantID), "variant")
	return err
}

func (SiteRepository) AssortmentOrgUnit(tx *gorm.DB, id uuid.UUID) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.AssortmentOrgUnit, id), "assortment")
}

func (SiteRepository) ResetAssortment(tx *gorm.DB, id uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.ResetAssortment, id), "assortment")
	return err
}

func (SiteRepository) ListAssortments(tx *gorm.DB, orgUnitID, variantID *uuid.UUID, p pagination.Params) ([]model.Assortment, error) {
	var out []model.Assortment
	return out, tx.Raw(script.ListAssortments, orgUnitID, orgUnitID, variantID, variantID,
		p.FetchLimit(), p.Offset()).Scan(&out).Error
}

func (SiteRepository) AvailabilityChanges(tx *gorm.DB, locationID uuid.UUID, since int64, limit int) ([]model.AvailabilityChange, error) {
	var out []model.AvailabilityChange
	return out, tx.Raw(script.AvailabilityChanges, locationID, since, limit).Scan(&out).Error
}

func (SiteRepository) RangedByDefault(tx *gorm.DB) (bool, error) {
	var b bool
	return b, tx.Raw(script.RangedByDefault).Row().Scan(&b)
}

func (SiteRepository) TaxCategories(tx *gorm.DB) ([]model.TaxCategory, error) {
	var out []model.TaxCategory
	return out, tx.Raw(script.ListTaxCategories).Scan(&out).Error
}
