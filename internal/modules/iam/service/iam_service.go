package service

import (
	"context"
	"strings"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/iam/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/authz"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const permManage = "iam.manage"

type Repository interface {
	ListPermissions(tx *gorm.DB) ([]model.Permission, error)
	ListRoles(tx *gorm.DB) ([]model.Role, error)
	GetRole(tx *gorm.DB, id uuid.UUID) (*model.Role, error)
	InsertRole(tx *gorm.DB, in model.CreateRoleRequest) (uuid.UUID, error)
	UpdateRole(tx *gorm.DB, id uuid.UUID, in model.UpdateRoleRequest) error
	ReplaceRolePermissions(tx *gorm.DB, roleID uuid.UUID, perms []string) error
	RolePermissionsNotHeld(tx *gorm.DB, roleID, grantorMembershipID, orgUnitID uuid.UUID) ([]string, error)
	PermissionsNotHeld(tx *gorm.DB, perms []string, membershipID uuid.UUID) ([]string, error)
	ListMemberships(tx *gorm.DB, f model.MembershipFilter, p pagination.Params) ([]model.Membership, error)
	GetMembership(tx *gorm.DB, id uuid.UUID) (*model.Membership, error)
	UpdateMembership(tx *gorm.DB, id uuid.UUID, in model.UpdateMembershipRequest) error
	ListAssignments(tx *gorm.DB, membershipID uuid.UUID) ([]model.RoleAssignment, error)
	GetAssignment(tx *gorm.DB, membershipID, id uuid.UUID) (*model.RoleAssignment, error)
	InsertAssignment(tx *gorm.DB, membershipID uuid.UUID, in model.AssignRoleRequest) (uuid.UUID, error)
	DeleteAssignment(tx *gorm.DB, membershipID, id uuid.UUID) error
	LocationVisible(tx *gorm.DB, id uuid.UUID) error
	FindUserID(tx *gorm.DB, email string) (*uuid.UUID, error)
	InsertUser(tx *gorm.DB, email, name string, passwordHash *string) (uuid.UUID, error)
	InsertMembership(tx *gorm.DB, tenantID, userID uuid.UUID, in model.CreateMembershipRequest) (uuid.UUID, error)
	InsertMembershipRole(tx *gorm.DB, tenantID, membershipID uuid.UUID, in model.AssignRoleRequest) error
}

type Service struct {
	db      *database.DB
	repo    Repository
	members *cache.TTL[string, *reqctx.RequestContext]
}

func New(deps modules.Deps, repo Repository) *Service {
	return &Service{db: deps.DB, repo: repo, members: deps.Memberships}
}

func (s *Service) Permissions(ctx context.Context) (out []model.Permission, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListPermissions(tx)
		return err
	})
	return
}

// ------------------------------------------------------------------ roles --

func (s *Service) Roles(ctx context.Context) (out []model.Role, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListRoles(tx)
		return err
	})
	if out == nil {
		out = []model.Role{}
	}
	return
}

func (s *Service) Role(ctx context.Context, id uuid.UUID) (out *model.Role, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetRole(tx, id)
		return err
	})
	return
}

func (s *Service) CreateRole(ctx context.Context, in model.CreateRoleRequest) (out *model.Role, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.guardPermissionList(ctx, tx, in.Permissions); err != nil {
			return err
		}
		id, err := s.repo.InsertRole(tx, in)
		if err != nil {
			return err
		}
		if err := s.repo.ReplaceRolePermissions(tx, id, in.Permissions); err != nil {
			return err
		}
		out, err = s.repo.GetRole(tx, id)
		return err
	})
	return
}

func (s *Service) UpdateRole(ctx context.Context, id uuid.UUID, in model.UpdateRoleRequest) (out *model.Role, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.repo.UpdateRole(tx, id, in); err != nil {
			return err
		}
		out, err = s.repo.GetRole(tx, id)
		return err
	})
	return
}

// SetRolePermissions replaces the role's permission set. Every holder of the
// role is affected, so the whole tenant's membership cache is dropped.
func (s *Service) SetRolePermissions(ctx context.Context, id uuid.UUID, in model.SetRolePermissionsRequest) (out *model.Role, err error) {
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		role, err := s.repo.GetRole(tx, id)
		if err != nil {
			return err
		}
		if role.IsSystem {
			return apperror.BusinessRule("system roles cannot be edited; copy it into a new role")
		}
		if err := s.guardPermissionList(ctx, tx, in.Permissions); err != nil {
			return err
		}
		if err := s.repo.ReplaceRolePermissions(tx, id, in.Permissions); err != nil {
			return err
		}
		out, err = s.repo.GetRole(tx, id)
		return err
	})
	if err == nil {
		s.invalidateTenant(ctx)
	}
	return
}

// guardPermissionList: a user may only put permissions they hold themselves
// into a role (no privilege escalation through role editing).
func (s *Service) guardPermissionList(ctx context.Context, tx *gorm.DB, perms []string) error {
	rc := reqctx.From(ctx)
	if rc.Principal != reqctx.PrincipalUser || len(perms) == 0 {
		return nil
	}
	missing, err := s.repo.PermissionsNotHeld(tx, perms, rc.MembershipID)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return apperror.Forbidden("you cannot grant permissions you do not hold: " + strings.Join(missing, ", "))
	}
	return nil
}

// ------------------------------------------------------------ memberships --

func (s *Service) Memberships(ctx context.Context, f model.MembershipFilter, p pagination.Params) ([]model.Membership, pagination.Meta, error) {
	var rows []model.Membership
	err := s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = s.repo.ListMemberships(tx, f, p)
		return err
	})
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	items, meta := pagination.Trim(rows, p)
	return items, meta, nil
}

func (s *Service) Membership(ctx context.Context, id uuid.UUID) (out *model.Membership, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetMembership(tx, id)
		return err
	})
	return
}

// CreateMembership adds a person to the tenant with at least one role. The
// grant checks are the same as AssignRole (you can only grant what you hold,
// where you hold iam.manage); the writes run on the platform pool because a
// new person needs a global iam.users row.
func (s *Service) CreateMembership(ctx context.Context, in model.CreateMembershipRequest) (*model.CreateMembershipResult, error) {
	rc := reqctx.From(ctx)
	err := s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		if in.DefaultLocationID != nil {
			if err := s.repo.LocationVisible(tx, *in.DefaultLocationID); err != nil {
				return err
			}
		}
		for _, r := range in.Roles {
			if err := authz.RequireAt(ctx, tx, permManage, r.OrgUnitID); err != nil {
				return err
			}
			if rc.Principal == reqctx.PrincipalUser {
				missing, err := s.repo.RolePermissionsNotHeld(tx, r.RoleID, rc.MembershipID, r.OrgUnitID)
				if err != nil {
					return err
				}
				if len(missing) > 0 {
					return apperror.Forbidden("you cannot grant a role with permissions you do not hold here: " + strings.Join(missing, ", "))
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	var out model.CreateMembershipResult
	var membershipID uuid.UUID
	email := strings.TrimSpace(in.Email)
	err = s.db.PlatformTenantTx(ctx, rc.TenantID, func(tx *gorm.DB) error {
		userID, err := s.repo.FindUserID(tx, email)
		if err != nil {
			return err
		}
		if userID == nil {
			pw := in.Password
			if pw == "" {
				pw = security.TemporaryPassword()
				out.TemporaryPassword = &pw
			}
			hash, err := security.HashPassword(pw)
			if err != nil {
				return apperror.Internal(err)
			}
			name := strings.TrimSpace(in.DisplayName)
			if name == "" {
				name = email
			}
			id, err := s.repo.InsertUser(tx, email, name, &hash)
			if err != nil {
				return err
			}
			userID, out.UserCreated = &id, true
		}
		if membershipID, err = s.repo.InsertMembership(tx, rc.TenantID, *userID, in); err != nil {
			return err
		}
		for _, r := range in.Roles {
			if err := s.repo.InsertMembershipRole(tx, rc.TenantID, membershipID, r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	m, err := s.Membership(ctx, membershipID)
	if err != nil {
		return nil, err
	}
	out.Membership = *m
	return &out, nil
}

func (s *Service) UpdateMembership(ctx context.Context, id uuid.UUID, in model.UpdateMembershipRequest) (out *model.Membership, err error) {
	if rc := reqctx.From(ctx); rc.MembershipID == id && in.Status != nil && *in.Status != "active" {
		return nil, apperror.BusinessRule("you cannot suspend or remove your own membership")
	}
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := s.repo.UpdateMembership(tx, id, in); err != nil {
			return err
		}
		out, err = s.repo.GetMembership(tx, id)
		return err
	})
	if err == nil {
		s.invalidate(ctx, id)
	}
	return
}

// ------------------------------------------------------- role assignments --

func (s *Service) Assignments(ctx context.Context, membershipID uuid.UUID) (out []model.RoleAssignment, err error) {
	err = s.db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListAssignments(tx, membershipID)
		return err
	})
	if out == nil {
		out = []model.RoleAssignment{}
	}
	return
}

// AssignRole grants a role on an org subtree. The grantor needs iam.manage at
// that node AND must hold every permission of the role there.
func (s *Service) AssignRole(ctx context.Context, membershipID uuid.UUID, in model.AssignRoleRequest) (out []model.RoleAssignment, err error) {
	rc := reqctx.From(ctx)
	err = s.db.Tx(ctx, func(tx *gorm.DB) error {
		if err := authz.RequireAt(ctx, tx, permManage, in.OrgUnitID); err != nil {
			return err
		}
		if rc.Principal == reqctx.PrincipalUser {
			missing, err := s.repo.RolePermissionsNotHeld(tx, in.RoleID, rc.MembershipID, in.OrgUnitID)
			if err != nil {
				return err
			}
			if len(missing) > 0 {
				return apperror.Forbidden("you cannot grant a role with permissions you do not hold here: " + strings.Join(missing, ", "))
			}
		}
		if _, err := s.repo.InsertAssignment(tx, membershipID, in); err != nil {
			return err
		}
		out, err = s.repo.ListAssignments(tx, membershipID)
		return err
	})
	if err == nil {
		s.invalidate(ctx, membershipID)
	}
	return
}

func (s *Service) RevokeRole(ctx context.Context, membershipID, assignmentID uuid.UUID) error {
	err := s.db.Tx(ctx, func(tx *gorm.DB) error {
		a, err := s.repo.GetAssignment(tx, membershipID, assignmentID)
		if err != nil {
			return err
		}
		if err := authz.RequireAt(ctx, tx, permManage, a.OrgUnitID); err != nil {
			return err
		}
		return s.repo.DeleteAssignment(tx, membershipID, assignmentID)
	})
	if err == nil {
		s.invalidate(ctx, membershipID)
	}
	return err
}

// ------------------------------------------------------- cache invalidation --

func (s *Service) invalidate(ctx context.Context, membershipID uuid.UUID) {
	s.members.Delete(modules.MembershipCacheKey(reqctx.From(ctx).TenantID.String(), membershipID.String()))
}

func (s *Service) invalidateTenant(ctx context.Context) {
	prefix := reqctx.From(ctx).TenantID.String() + ":"
	s.members.DeleteFunc(func(k string) bool { return strings.HasPrefix(k, prefix) })
}
