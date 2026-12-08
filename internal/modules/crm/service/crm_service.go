// Package service: customer master data. Customers are tenant-wide (not
// location-scoped); anonymization implements data-privacy erasure.
package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/crm/model"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository interface {
	ListGroups(tx *gorm.DB) ([]model.CustomerGroup, error)
	InsertGroup(tx *gorm.DB, in model.CreateGroupRequest) (*model.CustomerGroup, error)
	ListCustomers(tx *gorm.DB, f model.CustomerFilter, p pagination.Params) ([]model.Customer, error)
	GetCustomer(tx *gorm.DB, id uuid.UUID) (*model.Customer, error)
	InsertCustomer(tx *gorm.DB, in model.CreateCustomerRequest) (*model.Customer, error)
	UpdateCustomer(tx *gorm.DB, id uuid.UUID, in model.UpdateCustomerRequest) (*model.Customer, error)
	Anonymize(tx *gorm.DB, id uuid.UUID) (*model.Customer, error)
}

type Service struct {
	db   *database.DB
	repo Repository
}

func New(db *database.DB, repo Repository) *Service { return &Service{db: db, repo: repo} }

func (s *Service) Groups(ctx context.Context) ([]model.CustomerGroup, error) {
	out, err := database.Read(ctx, s.db, s.repo.ListGroups)
	return sqlx.OrEmpty(out), err
}

func (s *Service) CreateGroup(ctx context.Context, in model.CreateGroupRequest) (*model.CustomerGroup, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.CustomerGroup, error) { return s.repo.InsertGroup(tx, in) })
}

func (s *Service) Customers(ctx context.Context, f model.CustomerFilter, p pagination.Params) ([]model.Customer, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.Customer, error) { return s.repo.ListCustomers(tx, f, p) })
}

func (s *Service) Customer(ctx context.Context, id uuid.UUID) (*model.Customer, error) {
	return database.Read(ctx, s.db, func(tx *gorm.DB) (*model.Customer, error) { return s.repo.GetCustomer(tx, id) })
}

func (s *Service) CreateCustomer(ctx context.Context, in model.CreateCustomerRequest) (*model.Customer, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Customer, error) { return s.repo.InsertCustomer(tx, in) })
}

func (s *Service) UpdateCustomer(ctx context.Context, id uuid.UUID, in model.UpdateCustomerRequest) (*model.Customer, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Customer, error) { return s.repo.UpdateCustomer(tx, id, in) })
}

// Anonymize strips PII but keeps the row (sales still reference it).
func (s *Service) Anonymize(ctx context.Context, id uuid.UUID, _ struct{}) (*model.Customer, error) {
	return database.Write(ctx, s.db, func(tx *gorm.DB) (*model.Customer, error) { return s.repo.Anonymize(tx, id) })
}
