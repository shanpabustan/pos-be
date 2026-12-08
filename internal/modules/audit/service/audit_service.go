// Package service: read-only access to the audit log and business events.
package service

import (
	"context"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/audit/model"
	"golang-template-v3.2/internal/modules/audit/repository"
	"golang-template-v3.2/internal/shared/pagination"

	"gorm.io/gorm"
)

type Service struct {
	db   *database.DB
	repo *repository.Repository
}

func New(db *database.DB, repo *repository.Repository) *Service { return &Service{db: db, repo: repo} }

func (s *Service) Log(ctx context.Context, f model.LogFilter, p pagination.Params) ([]model.LogEntry, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.LogEntry, error) { return s.repo.ListLog(tx, f, p) })
}

func (s *Service) Events(ctx context.Context, f model.EventFilter, p pagination.Params) ([]model.BusinessEvent, pagination.Meta, error) {
	return database.Paged(ctx, s.db, p, func(tx *gorm.DB) ([]model.BusinessEvent, error) { return s.repo.ListEvents(tx, f, p) })
}
