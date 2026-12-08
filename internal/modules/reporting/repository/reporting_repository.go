package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/reporting/model"
	"golang-template-v3.2/internal/modules/reporting/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) Sales(tx *gorm.DB, q model.SalesQuery, p pagination.Params) ([]model.SalesRow, error) {
	sql, ok := script.SalesByGroup[q.GroupBy]
	if !ok {
		sql = script.SalesByGroup["day"]
	}
	var out []model.SalesRow
	return out, database.ScanAll(tx.Raw(sql, sqlx.Str(q.From), sqlx.Str(q.To), q.LocationID, q.LocationID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) Tenders(tx *gorm.DB, q model.SalesQuery, p pagination.Params) ([]model.TenderRow, error) {
	var out []model.TenderRow
	return out, database.ScanAll(tx.Raw(script.Tenders, sqlx.Str(q.From), sqlx.Str(q.To), q.LocationID, q.LocationID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) Stock(tx *gorm.DB, q model.StockQuery, p pagination.Params) ([]model.StockRow, error) {
	var out []model.StockRow
	return out, database.ScanAll(tx.Raw(script.Stock, sqlx.Str(q.Date), q.LocationID, q.LocationID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) Refresh(tx *gorm.DB, in model.RefreshRequest) (*model.RefreshResult, error) {
	var r model.RefreshResult
	return &r, database.ScanOne(tx.Raw(script.Refresh, in.From, in.To), &r, "refresh")
}
