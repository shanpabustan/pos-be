package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/storedvalue/model"
	"golang-template-v3.2/internal/modules/storedvalue/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) Issue(tx *gorm.DB, in model.IssueRequest) (*model.Account, error) {
	var a model.Account
	return &a, database.ScanOne(tx.Raw(script.Issue, in.Kind, in.CurrencyCode, in.Amount, in.CustomerID, in.AccountNo, in.ExpiresAt), &a, "account")
}

func (Repository) ListAccounts(tx *gorm.DB, f model.AccountFilter, p pagination.Params) ([]model.Account, error) {
	no, kind := sqlx.Str(f.AccountNo), sqlx.Str(f.Kind)
	var out []model.Account
	return out, database.ScanAll(tx.Raw(script.ListAccounts, no, no, f.CustomerID, f.CustomerID, kind, kind,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetAccount(tx *gorm.DB, id uuid.UUID) (*model.Account, error) {
	var a model.Account
	if err := database.ScanOne(tx.Raw(script.GetAccount, id), &a, "stored value account"); err != nil {
		return nil, err
	}
	return &a, database.ScanAll(tx.Raw(script.Ledger, id), &a.Ledger)
}

func (Repository) Post(tx *gorm.DB, id uuid.UUID, entryType string, amount decimal.Decimal, notes *string) error {
	_, err := database.ScanID(tx.Raw(script.Post, id, entryType, amount, notes), "ledger entry")
	return err
}

func (Repository) SetStatus(tx *gorm.DB, id uuid.UUID, in model.StatusRequest) (*model.Account, error) {
	var a model.Account
	return &a, database.UpdateVersioned(tx, &a, "stored value account", script.SetStatus, []any{in.Status, id, in.Version}, script.AccountExists, id)
}
