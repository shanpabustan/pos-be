// Package service: loyalty administration. Earning and redeeming happen
// automatically inside sales posting (sales.hook_after_sale / tenders).
package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/loyalty/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository interface {
	ListPrograms(tx *gorm.DB) ([]model.Program, error)
	InsertProgram(tx *gorm.DB, in model.CreateProgramRequest) (*model.Program, error)
	ListAccounts(tx *gorm.DB, f model.AccountFilter, p pagination.Params) ([]model.Account, error)
	GetAccount(tx *gorm.DB, id uuid.UUID) (*model.Account, error)
	Enroll(tx *gorm.DB, customerID uuid.UUID) (uuid.UUID, error)
	Adjust(tx *gorm.DB, id uuid.UUID, in model.AdjustRequest) error
	Expire(tx *gorm.DB) (*model.ExpireResult, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

func (s *Service) Programs(ctx context.Context) ([]model.Program, error) {
	out, err := database.Read(ctx, s.db, s.repo.ListPrograms)
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateProgram(ctx context.Context, in model.CreateProgramRequest) (*model.Program, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Program, error) { return s.repo.InsertProgram(tx, in) })
}

func (s *Service) Accounts(ctx context.Context, f model.AccountFilter, p pagination.Params) ([]model.Account, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Account, error) { return s.repo.ListAccounts(tx, f, p) })
}

func (s *Service) Account(ctx context.Context, id uuid.UUID) (*model.Account, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) { return s.repo.GetAccount(tx, id) })
}

func (s *Service) Enroll(ctx context.Context, in model.EnrollRequest) (*model.Account, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) {
		id, err := s.repo.Enroll(tx, in.CustomerID)
		if err != nil {
			return nil, err
		}
		return s.repo.GetAccount(tx, id)
	})
}

func (s *Service) Adjust(ctx context.Context, id uuid.UUID, in model.AdjustRequest) (*model.Account, error) {
	if in.Points.IsZero() {
		return nil, apperror.BadRequest("points must not be zero")
	}
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) {
		if err := s.repo.Adjust(tx, id, in); err != nil {
			return nil, err
		}
		return s.repo.GetAccount(tx, id)
	})
}

// Expire runs FIFO point expiry for the tenant (also schedule it daily).
func (s *Service) Expire(ctx context.Context, _ struct{}) (*model.ExpireResult, error) {
	return database.Write(ctx, s.db, s.repo.Expire)
}
