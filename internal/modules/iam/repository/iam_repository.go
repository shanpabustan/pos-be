package repository

import (
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules/iam/model"
	"golang-template-v3.2/internal/modules/iam/script"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/pgtype"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Repository struct{}

func New() *Repository { return &Repository{} }

func (Repository) ListPermissions(tx *gorm.DB) ([]model.Permission, error) {
	var out []model.Permission
	return out, database.ScanAll(tx.Raw(script.ListPermissions), &out)
}

// ------------------------------------------------------------------ roles --

func (Repository) ListRoles(tx *gorm.DB) ([]model.Role, error) {
	var out []model.Role
	return out, database.ScanAll(tx.Raw(script.ListRoles), &out)
}

func (Repository) GetRole(tx *gorm.DB, id uuid.UUID) (*model.Role, error) {
	var r model.Role
	return &r, database.ScanOne(tx.Raw(script.GetRole, id), &r, "role")
}

func (Repository) InsertRole(tx *gorm.DB, in model.CreateRoleRequest) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertRole, in.Code, in.Name, in.Description), "role")
}

func (Repository) UpdateRole(tx *gorm.DB, id uuid.UUID, in model.UpdateRoleRequest) error {
	return database.UpdateVersioned(tx, &database.IDRow{}, "role",
		script.UpdateRole, []any{in.Name, in.Description, id, in.Version}, script.RoleExists, id)
}

func (Repository) ReplaceRolePermissions(tx *gorm.DB, roleID uuid.UUID, perms []string) error {
	if err := tx.Exec(script.DeleteRolePermissions, roleID).Error; err != nil {
		return err
	}
	if len(perms) == 0 {
		return nil
	}
	return tx.Exec(script.InsertRolePermissions, roleID, pgtype.TextArray(perms)).Error
}

func (Repository) RolePermissionsNotHeld(tx *gorm.DB, roleID, grantorMembershipID, orgUnitID uuid.UUID) ([]string, error) {
	var out []string
	return out, tx.Raw(script.RolePermissionsNotHeld, roleID, grantorMembershipID, orgUnitID).Scan(&out).Error
}

func (Repository) PermissionsNotHeld(tx *gorm.DB, perms []string, membershipID uuid.UUID) ([]string, error) {
	var out []string
	return out, tx.Raw(script.PermissionsNotHeldAnywhere, pgtype.TextArray(perms), membershipID).Scan(&out).Error
}

// ------------------------------------------------------------ memberships --

func (Repository) ListMemberships(tx *gorm.DB, f model.MembershipFilter, p pagination.Params) ([]model.Membership, error) {
	status, q := nullStr(f.Status), nullStr(f.Q)
	var out []model.Membership
	return out, database.ScanAll(tx.Raw(script.ListMemberships, status, status, q, q, q, q, p.FetchLimit(), p.Offset()), &out)
}

func (Repository) GetMembership(tx *gorm.DB, id uuid.UUID) (*model.Membership, error) {
	var m model.Membership
	return &m, database.ScanOne(tx.Raw(script.GetMembership, id), &m, "membership")
}

func (Repository) UpdateMembership(tx *gorm.DB, id uuid.UUID, in model.UpdateMembershipRequest) error {
	return database.UpdateVersioned(tx, &database.IDRow{}, "membership", script.UpdateMembership,
		[]any{in.EmployeeCode, in.Status, in.DefaultLocationID, in.Status, id, in.Version},
		script.MembershipExists, id)
}

// ------------------------------------------------------- role assignments --

func (Repository) ListAssignments(tx *gorm.DB, membershipID uuid.UUID) ([]model.RoleAssignment, error) {
	var out []model.RoleAssignment
	return out, database.ScanAll(tx.Raw(script.ListAssignments, membershipID), &out)
}

func (Repository) GetAssignment(tx *gorm.DB, membershipID, id uuid.UUID) (*model.RoleAssignment, error) {
	var a model.RoleAssignment
	return &a, database.ScanOne(tx.Raw(script.GetAssignment, id, membershipID), &a, "role assignment")
}

func (Repository) InsertAssignment(tx *gorm.DB, membershipID uuid.UUID, in model.AssignRoleRequest) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertAssignment, membershipID, in.RoleID, in.OrgUnitID, in.ValidTo), "role assignment")
}

func (Repository) DeleteAssignment(tx *gorm.DB, membershipID, id uuid.UUID) error {
	res := tx.Exec(script.DeleteAssignment, id, membershipID)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound("role assignment")
	}
	return nil
}

func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ------------------------------------------------------ create membership --

func (Repository) LocationVisible(tx *gorm.DB, id uuid.UUID) error {
	_, err := database.ScanID(tx.Raw(script.LocationVisible, id), "location")
	return err
}

// FindUserID runs on the platform pool.
func (Repository) FindUserID(tx *gorm.DB, email string) (*uuid.UUID, error) {
	var rows []database.IDRow
	if err := tx.Raw(script.FindUserIDByEmail, email).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0].ID, nil
}

func (Repository) InsertUser(tx *gorm.DB, email, name string, passwordHash *string) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertUser, email, name, passwordHash), "user")
}

func (Repository) InsertMembership(tx *gorm.DB, tenantID, userID uuid.UUID, in model.CreateMembershipRequest) (uuid.UUID, error) {
	return database.ScanID(tx.Raw(script.InsertMembership, tenantID, userID, in.EmployeeCode, in.DefaultLocationID), "membership")
}

func (Repository) InsertMembershipRole(tx *gorm.DB, tenantID, membershipID uuid.UUID, in model.AssignRoleRequest) error {
	_, err := database.ScanID(tx.Raw(script.InsertMembershipRole, tenantID, membershipID, in.ValidTo,
		tenantID, in.RoleID, tenantID, in.OrgUnitID), "role or org unit")
	return err
}
