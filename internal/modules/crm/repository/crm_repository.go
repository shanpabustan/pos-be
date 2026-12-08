package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/crm/model"
	"golang-template-v3.2/internal/modules/crm/script"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"
	"golang-template-v3.2/internal/shared/sqlx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListGroups(tx *gorm.DB) ([]model.CustomerGroup, error) {
	var out []model.CustomerGroup
	return out, database.ScanAll(tx.Raw(script.ListGroups), &out)
}

func (Repository) InsertGroup(tx *gorm.DB, in model.CreateGroupRequest) (*model.CustomerGroup, error) {
	var g model.CustomerGroup
	return &g, database.ScanOne(tx.Raw(script.InsertGroup, in.Code, in.Name, in.Description), &g, "customer group")
}

func (Repository) ListCustomers(tx *gorm.DB, f model.CustomerFilter, p pagination.Params) ([]model.Customer, error) {
	st, q := sqlx.Str(f.Status), sqlx.Str(f.Q)
	var out []model.Customer
	return out, database.ScanAll(tx.Raw(script.ListCustomers, st, st, f.GroupID, f.GroupID, q, q, q, q, q,
		p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetCustomer(tx *gorm.DB, id uuid.UUID) (*model.Customer, error) {
	var c model.Customer
	return &c, database.ScanOne(tx.Raw(script.GetCustomer, id), &c, "customer")
}

func (Repository) InsertCustomer(tx *gorm.DB, in model.CreateCustomerRequest) (*model.Customer, error) {
	var c model.Customer
	return &c, database.ScanOne(tx.Raw(script.InsertCustomer, in.CustomerNo, in.Name, in.Phone, in.Email, in.BirthDate,
		in.TaxID, sqlx.JSON(in.Addresses), sqlx.JSON(in.Consent), in.HomeLocationID, in.CustomerGroupID, in.Notes,
		tags(in.Tags)), &c, "customer")
}

func (Repository) UpdateCustomer(tx *gorm.DB, id uuid.UUID, in model.UpdateCustomerRequest) (*model.Customer, error) {
	var c model.Customer
	return &c, database.UpdateVersioned(tx, &c, "customer", script.UpdateCustomer, []any{
		in.Name, in.Phone, in.Email, in.BirthDate, in.TaxID, sqlx.JSON(in.Addresses), sqlx.JSON(in.Consent),
		in.HomeLocationID, in.CustomerGroupID, in.Status, in.Notes, tags(in.Tags), id, in.Version,
	}, script.CustomerExists, id)
}

func (Repository) Anonymize(tx *gorm.DB, id uuid.UUID) (*model.Customer, error) {
	var c model.Customer
	return &c, database.ScanOne(tx.Raw(script.Anonymize, id), &c, "customer")
}

func tags(t []string) any {
	if t == nil {
		return nil
	}
	return pgtype.TextArray(t)
}
