package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/platform/model"
	"golang-template-v3.2/internal/modules/platform/script"
	"golang-template-v3.2/internal/shared/apperror"

	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) GetTenant(tx *gorm.DB) (*model.Tenant, error) {
	var t model.Tenant
	return &t, database.ScanOne(tx.Raw(script.GetTenant), &t, "tenant")
}

func (Repository) ListFeatures(tx *gorm.DB) ([]model.Feature, error) {
	var out []model.Feature
	return out, database.ScanAll(tx.Raw(script.ListFeatures), &out)
}

func (Repository) ListSettings(tx *gorm.DB) ([]model.Setting, error) {
	var out []model.Setting
	return out, database.ScanAll(tx.Raw(script.ListSettings), &out)
}

func (Repository) GetSetting(tx *gorm.DB, key string) (*model.Setting, error) {
	var s model.Setting
	return &s, database.ScanOne(tx.Raw(script.GetSetting, key), &s, "setting")
}

func (Repository) UpsertSetting(tx *gorm.DB, key string, value []byte) (*model.Setting, error) {
	var s model.Setting
	return &s, database.ScanOne(tx.Raw(script.UpsertSetting, key, string(value)), &s, "setting")
}

func (Repository) DeleteSetting(tx *gorm.DB, key string) error {
	res := tx.Exec(script.DeleteSetting, key)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("setting")
	}
	return nil
}
