package service

import (
	"context"
	"encoding/json"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/platform/model"
	"golang-template-v3.2/internal/shared/apperror"

	"gorm.io/gorm"
)

type Repository interface {
	GetTenant(tx *gorm.DB) (*model.Tenant, error)
	ListFeatures(tx *gorm.DB) ([]model.Feature, error)
	ListSettings(tx *gorm.DB) ([]model.Setting, error)
	GetSetting(tx *gorm.DB, key string) (*model.Setting, error)
	UpsertSetting(tx *gorm.DB, key string, value []byte) (*model.Setting, error)
	DeleteSetting(tx *gorm.DB, key string) error
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

func (s *Service) Tenant(ctx context.Context) (out *model.Tenant, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetTenant(tx)
		return err
	})
	return
}

func (s *Service) Features(ctx context.Context) (out []model.Feature, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListFeatures(tx)
		return err
	})
	return
}

func (s *Service) Settings(ctx context.Context) (out []model.Setting, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListSettings(tx)
		return err
	})
	if out == nil {
		out = []model.Setting{}
	}
	return
}

func (s *Service) Setting(ctx context.Context, key string) (out *model.Setting, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetSetting(tx, key)
		return err
	})
	return
}

func (s *Service) PutSetting(ctx context.Context, key string, in model.PutSettingRequest) (out *model.Setting, err error) {
	if !json.Valid(in.Value) {
		return nil, apperror.BadRequest("value must be valid JSON")
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.UpsertSetting(tx, key, in.Value)
		return err
	})
	return
}

func (s *Service) DeleteSetting(ctx context.Context, key string) error {
	return s.db.Tx(ctx, func(tx *gorm.DB) error { return s.repo.DeleteSetting(tx, key) })
}
