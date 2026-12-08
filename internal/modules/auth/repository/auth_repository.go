// Package repository runs the auth module's SQL. Repositories are stateless:
// every method takes the *gorm.DB (transaction) to run on, so the service
// decides the transaction boundary and which pool (tenant vs platform) to use.
package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/auth/model"
	"golang-template-v3.2/internal/modules/auth/script"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

// FindCredential returns (nil, nil) when no user has that email.
func (Repository) FindCredential(tx *gorm.DB, email string) (*model.UserCredential, error) {
	var u model.UserCredential
	res := tx.Raw(script.FindUserCredentialByEmail, email).Scan(&u)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	return &u, nil
}

func (Repository) FindUser(tx *gorm.DB, id uuid.UUID) (*model.User, error) {
	var u model.User
	return &u, database.ScanOne(tx.Raw(script.FindUserByID, id), &u, "user")
}

func (Repository) TouchLastLogin(tx *gorm.DB, id uuid.UUID) error {
	return tx.Exec(script.TouchLastLogin, id).Error
}

func (Repository) ListMemberships(tx *gorm.DB, userID uuid.UUID) ([]model.MembershipOption, error) {
	var out []model.MembershipOption
	return out, database.ScanAll(tx.Raw(script.ListMembershipsForUser, userID), &out)
}

func (Repository) FindMembershipInTenant(tx *gorm.DB, userID, tenantID uuid.UUID) (*model.MembershipOption, error) {
	var m model.MembershipOption
	return &m, database.ScanOne(tx.Raw(script.FindMembershipForUserInTenant, userID, tenantID), &m, "membership")
}

func (Repository) FindMembershipBySlug(tx *gorm.DB, userID uuid.UUID, slug string) (*model.MembershipOption, error) {
	var m model.MembershipOption
	return &m, database.ScanOne(tx.Raw(script.FindMembershipForUserBySlug, userID, slug), &m, "membership")
}

func (Repository) ResolveMembership(tx *gorm.DB, membershipID, userID uuid.UUID) (*model.ResolvedMembership, error) {
	var r model.ResolvedMembership
	return &r, database.ScanOne(tx.Raw(script.ResolveMembership, membershipID, userID), &r, "active membership")
}

// FindAPIKey returns (nil, nil) when the prefix is unknown, revoked or expired.
func (Repository) FindAPIKey(tx *gorm.DB, prefix string) (*model.APIKeyRecord, error) {
	var k model.APIKeyRecord
	res := tx.Raw(script.FindAPIKeyByPrefix, prefix).Scan(&k)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	return &k, nil
}

func (Repository) APIClientScope(tx *gorm.DB, orgUnitID uuid.UUID) (*model.TenantScopeExtras, error) {
	var s model.TenantScopeExtras
	return &s, database.ScanOne(tx.Raw(script.APIClientScope, orgUnitID), &s, "org unit")
}

func (Repository) TouchAPIKey(tx *gorm.DB, tenantID, keyID uuid.UUID) error {
	return tx.Exec(script.TouchAPIKey, tenantID, keyID).Error
}
