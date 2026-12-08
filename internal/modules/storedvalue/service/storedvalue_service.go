// Package service: gift card / store credit administration. Redemption and
// refund-to-credit happen inside sales posting (tenders gift_card / store_credit).
package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/storedvalue/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repository interface {
	Issue(tx *gorm.DB, in model.IssueRequest) (*model.Account, error)
	ListAccounts(tx *gorm.DB, f model.AccountFilter, p pagination.Params) ([]model.Account, error)
	GetAccount(tx *gorm.DB, id uuid.UUID) (*model.Account, error)
	Post(tx *gorm.DB, id uuid.UUID, entryType string, amount decimal.Decimal, notes *string) error
	SetStatus(tx *gorm.DB, id uuid.UUID, in model.StatusRequest) (*model.Account, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

func (s *Service) Issue(ctx context.Context, in model.IssueRequest) (*model.Account, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) {
		a, err := s.repo.Issue(tx, in)
		if err != nil {
			return nil, err
		}
		return s.repo.GetAccount(tx, a.ID)
	})
}

func (s *Service) Accounts(ctx context.Context, f model.AccountFilter, p pagination.Params) ([]model.Account, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Account, error) { return s.repo.ListAccounts(tx, f, p) })
}

func (s *Service) Account(ctx context.Context, id uuid.UUID) (*model.Account, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) { return s.repo.GetAccount(tx, id) })
}

func (s *Service) Load(ctx context.Context, id uuid.UUID, in model.LoadRequest) (*model.Account, error) {
	return s.post(ctx, id, "load", in.Amount, in.Notes)
}

func (s *Service) Adjust(ctx context.Context, id uuid.UUID, in model.AdjustRequest) (*model.Account, error) {
	if in.Amount.IsZero() {
		return nil, apperror.BadRequest("amount must not be zero")
	}
	return s.post(ctx, id, "adjust", in.Amount, &in.Notes)
}

func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, in model.StatusRequest) (*model.Account, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) { return s.repo.SetStatus(tx, id, in) })
}

func (s *Service) post(ctx context.Context, id uuid.UUID, kind string, amount decimal.Decimal, notes *string) (*model.Account, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Account, error) {
		if err := s.repo.Post(tx, id, kind, amount, notes); err != nil {
			return nil, err
		}
		return s.repo.GetAccount(tx, id)
	})
}
