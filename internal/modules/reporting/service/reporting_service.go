// Package service: reports read pre-aggregated tables (cheap enough for a
// dashboard); the worker refreshes them hourly, POST /reports/refresh on demand.
package service

import (
	"context"
	"time"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/reporting/model"
	"golang-template-v3.2/internal/modules/reporting/repository"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"

	"gorm.io/gorm"
)

const maxRefreshDays = 93

type Service struct {
	db   *database.DB
	repo *repository.Repository
}

func New(db *database.DB, repo *repository.Repository) *Service { return &Service{db: db, repo: repo} }

func (s *Service) Sales(ctx context.Context, q model.SalesQuery, p pagination.Params) ([]model.SalesRow, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.SalesRow, error) { return s.repo.Sales(tx, q, p) })
}

func (s *Service) Tenders(ctx context.Context, q model.SalesQuery, p pagination.Params) ([]model.TenderRow, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.TenderRow, error) { return s.repo.Tenders(tx, q, p) })
}

func (s *Service) Stock(ctx context.Context, q model.StockQuery, p pagination.Params) ([]model.StockRow, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.StockRow, error) { return s.repo.Stock(tx, q, p) })
}

func (s *Service) Refresh(ctx context.Context, in model.RefreshRequest) (*model.RefreshResult, error) {
	from, _ := time.Parse("2006-01-02", in.From)
	to, _ := time.Parse("2006-01-02", in.To)
	if to.Before(from) || to.Sub(from) > maxRefreshDays*24*time.Hour {
		return nil, apperror.BadRequest("refresh range must be 0-93 days and from <= to")
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.RefreshResult, error) { return s.repo.Refresh(tx, in) })
}
