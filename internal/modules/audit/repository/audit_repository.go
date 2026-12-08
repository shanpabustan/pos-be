package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/audit/model"
	"golang-template-v3.2/internal/modules/audit/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListLog(tx *gorm.DB, f model.LogFilter, p pagination.Params) ([]model.LogEntry, error) {
	et, rid := sqlx.Str(f.EntityType), sqlx.Str(f.RequestID)
	var out []model.LogEntry
	return out, database.ScanAll(tx.Raw(script.ListLog, sqlx.Str(f.From), sqlx.Str(f.To), et, et, f.EntityID, f.EntityID,
		f.ActorUserID, f.ActorUserID, rid, rid, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) ListEvents(tx *gorm.DB, f model.EventFilter, p pagination.Params) ([]model.BusinessEvent, error) {
	ev := sqlx.Str(f.Event)
	var out []model.BusinessEvent
	return out, database.ScanAll(tx.Raw(script.ListEvents, sqlx.Str(f.From), sqlx.Str(f.To), ev, ev,
		f.LocationID, f.LocationID, p.FetchLimit(), p.Offset()), &out)
}
