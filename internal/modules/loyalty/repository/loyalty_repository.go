package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/loyalty/model"
	"golang-template-v3.2/internal/modules/loyalty/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListPrograms(tx *gorm.DB) ([]model.Program, error) {
	var out []model.Program
	return out, database.ScanAll(tx.Raw(script.ListPrograms), &out)
}

func (Repository) InsertProgram(tx *gorm.DB, in model.CreateProgramRequest) (*model.Program, error) {
	var p model.Program
	return &p, database.ScanOne(tx.Raw(script.InsertProgram, in.Code, in.Name, in.CurrencyCode, sqlx.JSON(in.EarnRules),
		sqlx.JSON(in.BurnRules), in.ExpiryMonths, in.AutoEnroll, in.IsDefault), &p, "loyalty program")
}

func (Repository) ListAccounts(tx *gorm.DB, f model.AccountFilter, p pagination.Params) ([]model.Account, error) {
	var out []model.Account
	return out, database.ScanAll(tx.Raw(script.ListAccounts, f.CustomerID, f.CustomerID, f.ProgramID, f.ProgramID,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetAccount(tx *gorm.DB, id uuid.UUID) (*model.Account, error) {
	var a model.Account
	if err := database.ScanOne(tx.Raw(script.GetAccount, id), &a, "loyalty account"); err != nil {
		return nil, err
	}
	return &a, database.ScanAll(tx.Raw(script.AccountLedger, id), &a.Ledger)
}

func (Repository) Enroll(tx *gorm.DB, customerID uuid.UUID) (uuid.UUID, error) {
	var r struct {
		ID *uuid.UUID `gorm:"column:id"`
	}
	if err := database.ScanOne(tx.Raw(script.Enroll, customerID), &r, "loyalty account"); err != nil {
		return uuid.Nil, err
	}
	if r.ID == nil {
		return uuid.Nil, apperror.BusinessRule("no active default loyalty program")
	}
	return *r.ID, nil
}

func (Repository) Adjust(tx *gorm.DB, id uuid.UUID, in model.AdjustRequest) error {
	_, err := database.ScanID(tx.Raw(script.Adjust, id, in.Points, in.Notes), "loyalty entry")
	return err
}

func (Repository) Expire(tx *gorm.DB) (*model.ExpireResult, error) {
	var r model.ExpireResult
	return &r, database.ScanOne(tx.Raw(script.Expire), &r, "result")
}
