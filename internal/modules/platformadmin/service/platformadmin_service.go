// Package service: the platform console. Platform admins (super_admin,
// support, billing) manage tenants, plans and feature modules, provision new
// tenants, open time-boxed support sessions to set a tenant up through the
// normal Back Office API, and pair POS devices. Every change is written to
// platform.admin_audit in the same transaction.
package service

import (
	"context"
	"strings"
	"time"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/platformadmin/model"
	"golang-template-v3.2/internal/modules/platformadmin/repository"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Devices is what the console needs from the devices module (declared by
// the consumer, implemented by devices/service).
type Devices interface {
	PairingCodeFor(ctx context.Context, tenantID, terminalID uuid.UUID) (any, error)
	ForgetDeviceKey(prefix string)
}

const defaultSupportMinutes = 60

type Service struct {
	db       *database.DB
	repo     repository.Repository
	tokens   *security.TokenManager
	members  *cache.TTL[string, *reqctx.RequestContext]
	roles    *cache.TTL[uuid.UUID, string]
	devices  Devices
	dummyPwd string
}

func New(deps modules.Deps, devices Devices) *Service {
	dummy, _ := security.HashPassword(uuid.NewString())
	return &Service{db: deps.DB, repo: repository.New(), tokens: deps.Tokens, members: deps.Memberships,
		roles: cache.NewTTL[uuid.UUID, string](deps.Config.MembershipCacheTTL), devices: devices, dummyPwd: dummy}
}

// tx runs fn on the platform pool with the admin as app.user_id (audit
// columns and created_by on tenant rows).
func (s *Service) tx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	rc := reqctx.From(ctx)
	return s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		if rc != nil {
			if err := tx.Exec(`SELECT set_config('app.user_id', ?, true), set_config('app.request_id', ?, true),
			                          set_config('app.client_ip', ?, true)`,
				rc.UserIDString(), rc.RequestID, rc.ClientIP).Error; err != nil {
				return err
			}
		}
		return fn(tx)
	})
}

func (s *Service) audit(ctx context.Context, tx *gorm.DB, action string, tenantID *uuid.UUID, targetType string,
	targetID *uuid.UUID, details any) error {
	rc := reqctx.From(ctx)
	return s.repo.Audit(tx, rc.UserID, action, tenantID, targetType, targetID, details, rc.RequestID, rc.ClientIP)
}

// forgetTenant drops cached permission snapshots of a tenant's members, so
// feature / status / support changes apply on the next request.
func (s *Service) forgetTenant(tenantID uuid.UUID) {
	prefix := tenantID.String() + ":"
	s.members.DeleteFunc(func(k string) bool { return strings.HasPrefix(k, prefix) })
}

func paged[T any](ctx context.Context, s *Service, p pagination.Params, fn func(tx *gorm.DB) ([]T, error)) ([]T, pagination.Meta, error) {
	var rows []T
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		rows, err = fn(tx)
		return err
	})
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	items, meta := pagination.Trim(rows, p)
	if items == nil {
		items = []T{}
	}
	return items, meta, nil
}

// ------------------------------------------------------------------- auth --

var errBadLogin = apperror.Unauthenticated("invalid email or password")

func (s *Service) Login(ctx context.Context, in model.LoginRequest) (*model.Session, error) {
	var cred *model.AdminCredential
	if err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		cred, err = s.repo.AdminCredential(tx, strings.TrimSpace(in.Email))
		return err
	}); err != nil {
		return nil, err
	}
	if cred == nil || cred.PasswordHash == nil {
		_, _ = security.VerifyPassword(s.dummyPwd, in.Password)
		return nil, errBadLogin
	}
	if ok, err := security.VerifyPassword(*cred.PasswordHash, in.Password); err != nil || !ok {
		return nil, errBadLogin
	}
	if cred.Role == nil || cred.AdminStatus == nil || *cred.AdminStatus != "active" || cred.UserStatus != "active" {
		return nil, apperror.Forbidden("this account has no platform console access")
	}
	var out *model.Session
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		if err := s.repo.TouchLogin(tx, cred.UserID); err != nil {
			return err
		}
		if err := s.repo.Audit(tx, cred.UserID, "auth.login", nil, "", nil, nil,
			reqctx.From(ctx).RequestID, reqctx.From(ctx).ClientIP); err != nil {
			return err
		}
		var err error
		out, err = s.session(tx, cred.UserID)
		return err
	})
	return out, err
}

func (s *Service) Refresh(ctx context.Context, in model.RefreshRequest) (*model.Session, error) {
	claims, err := s.tokens.Parse(in.RefreshToken)
	if err != nil || claims.Type != security.TokenPlatformRefresh {
		return nil, apperror.Unauthenticated("invalid or expired refresh token")
	}
	userID, _ := claims.UserID()
	if _, err := s.ResolvePlatformAdmin(ctx, userID); err != nil {
		return nil, err
	}
	var out *model.Session
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		out, err = s.session(tx, userID)
		return err
	})
	return out, err
}

func (s *Service) session(tx *gorm.DB, userID uuid.UUID) (*model.Session, error) {
	admin, err := s.repo.GetAdmin(tx, userID)
	if err != nil {
		return nil, err
	}
	access, err := s.tokens.IssuePlatform(userID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	refresh, err := s.tokens.IssuePlatformRefresh(userID)
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &model.Session{AccessToken: access, RefreshToken: refresh, Admin: *admin}, nil
}

// ResolvePlatformAdmin implements middleware.PlatformResolver.
func (s *Service) ResolvePlatformAdmin(ctx context.Context, userID uuid.UUID) (string, error) {
	if role, ok := s.roles.Get(userID); ok {
		return role, nil
	}
	var role string
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		role, err = s.repo.ActiveRole(tx, userID)
		return err
	})
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", apperror.Unauthenticated("platform access was removed")
	}
	s.roles.Set(userID, role)
	return role, nil
}

func (s *Service) Me(ctx context.Context) (out *model.Admin, err error) {
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.GetAdmin(tx, reqctx.From(ctx).UserID)
		return err
	})
	return
}

// ---------------------------------------------------------------- admins --

func (s *Service) Admins(ctx context.Context) (out []model.Admin, err error) {
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListAdmins(tx)
		return err
	})
	if out == nil {
		out = []model.Admin{}
	}
	return
}

// CreateAdmin grants console access to a user (created when the email is new).
func (s *Service) CreateAdmin(ctx context.Context, in model.CreateAdminRequest) (*model.CreateAdminResult, error) {
	var out model.CreateAdminResult
	err := s.tx(ctx, func(tx *gorm.DB) error {
		id, err := s.repo.FindUser(tx, in.Email)
		if err != nil {
			return err
		}
		if id == nil {
			pw := in.Password
			if pw == "" {
				pw = security.TemporaryPassword()
				out.TemporaryPassword = &pw
			}
			hash, err := security.HashPassword(pw)
			if err != nil {
				return apperror.Internal(err)
			}
			name := in.DisplayName
			if name == "" {
				name = in.Email
			}
			newID, err := s.repo.InsertUser(tx, in.Email, name, &hash)
			if err != nil {
				return err
			}
			id = &newID
		}
		if err := s.repo.InsertAdmin(tx, *id, in.Role); err != nil {
			return err
		}
		a, err := s.repo.GetAdmin(tx, *id)
		if err != nil {
			return err
		}
		out.Admin = *a
		return s.audit(ctx, tx, "admin.create", nil, "platform_admin", id, map[string]any{"role": in.Role, "email": in.Email})
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) UpdateAdmin(ctx context.Context, userID uuid.UUID, in model.UpdateAdminRequest) (out *model.Admin, err error) {
	err = s.tx(ctx, func(tx *gorm.DB) error {
		demoting := (in.Role != nil && *in.Role != "super_admin") || (in.Status != nil && *in.Status != "active")
		if demoting {
			cur, err := s.repo.GetAdmin(tx, userID)
			if err != nil {
				return err
			}
			if cur.Role == "super_admin" {
				n, err := s.repo.OtherActiveSuperAdmins(tx, userID)
				if err != nil {
					return err
				}
				if n == 0 {
					return apperror.BusinessRule("keep at least one active super admin")
				}
			}
		}
		if out, err = s.repo.UpdateAdmin(tx, userID, in); err != nil {
			return err
		}
		return s.audit(ctx, tx, "admin.update", nil, "platform_admin", &userID, in)
	})
	if err == nil {
		s.roles.Delete(userID)
	}
	return
}

// --------------------------------------------------------------- tenants --

// Overview is the console dashboard: tenants, subscriptions by status and
// plan, monthly recurring revenue, payments and tenant sales in the last 30
// days, and the trials / renewals / past-due lists that need attention.
func (s *Service) Overview(ctx context.Context) (out *model.Overview, err error) {
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		if out, err = s.repo.Overview(tx); err != nil {
			return err
		}
		return s.repo.Dashboard(tx, out)
	})
	if out != nil {
		for _, l := range []*[]model.TenantBrief{&out.TrialsEnding, &out.RenewalsDue, &out.PastDue} {
			if *l == nil {
				*l = []model.TenantBrief{}
			}
		}
		for _, l := range []*[]model.MoneyByCurrency{&out.MRR, &out.Paid30d, &out.Sales30d} {
			if *l == nil {
				*l = []model.MoneyByCurrency{}
			}
		}
	}
	return
}

func (s *Service) Tenants(ctx context.Context, f model.TenantFilter, p pagination.Params) ([]model.Tenant, pagination.Meta, error) {
	return paged(ctx, s, p, func(tx *gorm.DB) ([]model.Tenant, error) { return s.repo.ListTenants(tx, f, p) })
}

func (s *Service) Tenant(ctx context.Context, id uuid.UUID) (*model.TenantDetail, error) {
	var out model.TenantDetail
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error { return s.detail(tx, id, &out) })
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) detail(tx *gorm.DB, id uuid.UUID, out *model.TenantDetail) error {
	t, err := s.repo.GetTenant(tx, id)
	if err != nil {
		return err
	}
	out.Tenant = *t
	if out.Features, err = s.repo.Features(tx, id); err != nil {
		return err
	}
	if out.Owners, err = s.repo.Owners(tx, id); err != nil {
		return err
	}
	if out.Owners == nil {
		out.Owners = []model.Member{}
	}
	return nil
}

// Provision creates a ready-to-sell tenant (see platform.provision_tenant).
func (s *Service) Provision(ctx context.Context, in model.ProvisionRequest) (*model.ProvisionResult, error) {
	payload := map[string]any{
		"slug": strings.ToLower(strings.TrimSpace(in.Slug)), "name": strings.TrimSpace(in.Name),
		"country_code": strings.ToUpper(in.CountryCode),
	}
	for k, v := range map[string]string{"status": in.Status, "base_currency": strings.ToUpper(in.BaseCurrency),
		"timezone": in.Timezone, "locale": in.Locale, "plan_code": in.PlanCode} {
		if v != "" {
			payload[k] = v
		}
	}
	if len(in.Modules) > 0 {
		payload["modules"] = in.Modules
	}
	if in.VATRate != nil {
		payload["vat_rate"] = in.VATRate.String()
	}
	if in.LegalEntity != nil {
		payload["legal_entity"] = in.LegalEntity
	}
	if in.Location != nil {
		payload["location"] = in.Location
	}
	if in.Terminal != nil {
		payload["terminal"] = in.Terminal
	}

	var out *model.ProvisionResult
	var temp *string
	err := s.tx(ctx, func(tx *gorm.DB) error {
		owner := map[string]any{"email": strings.TrimSpace(in.Owner.Email), "display_name": in.Owner.DisplayName}
		existing, err := s.repo.FindUser(tx, in.Owner.Email)
		if err != nil {
			return err
		}
		if existing == nil {
			pw := in.Owner.Password
			if pw == "" {
				pw = security.TemporaryPassword()
				temp = &pw
			}
			hash, err := security.HashPassword(pw)
			if err != nil {
				return apperror.Internal(err)
			}
			owner["password_hash"] = hash
		}
		if in.Owner.DisplayName == "" {
			delete(owner, "display_name")
		}
		payload["owner"] = owner
		if out, err = s.repo.Provision(tx, payload); err != nil {
			return err
		}
		return s.audit(ctx, tx, "tenant.provision", &out.TenantID, "tenant", &out.TenantID, map[string]any{
			"slug": out.Slug, "plan_code": in.PlanCode, "modules": out.Modules, "owner_email": in.Owner.Email,
			"owner_created": out.OwnerCreated})
	})
	if err != nil {
		return nil, err
	}
	if out.OwnerCreated {
		out.TemporaryPassword = temp
	}
	return out, nil
}

func (s *Service) UpdateTenant(ctx context.Context, id uuid.UUID, in model.UpdateTenantRequest) (*model.TenantDetail, error) {
	var out model.TenantDetail
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if err := s.repo.UpdateTenant(tx, id, in); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, "tenant.update", &id, "tenant", &id, in); err != nil {
			return err
		}
		return s.detail(tx, id, &out)
	})
	if err != nil {
		return nil, err
	}
	s.forgetTenant(id)
	return &out, nil
}

// SetFeatures turns modules on or off, keeping dependencies consistent.
func (s *Service) SetFeatures(ctx context.Context, id uuid.UUID, in model.SetFeaturesRequest) ([]model.Feature, error) {
	var out []model.Feature
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, id); err != nil {
			return err
		}
		mods, err := s.repo.Modules(tx)
		if err != nil {
			return err
		}
		info := map[string]repository.ModuleInfo{}
		for _, m := range mods {
			info[m.Code] = m
		}
		enabled, err := s.repo.EnabledModules(tx, id)
		if err != nil {
			return err
		}
		on := map[string]bool{}
		for _, c := range enabled {
			on[c] = true
		}
		for _, t := range in.Modules {
			m, ok := info[t.Code]
			switch {
			case !ok:
				return apperror.BusinessRule("unknown module " + t.Code)
			case m.IsCore:
				return apperror.BusinessRule(t.Code + " is a core module and is always on")
			}
			on[t.Code] = t.Enabled
		}
		for code, isOn := range on {
			if !isOn {
				continue
			}
			for _, dep := range info[code].DependsOn {
				if !info[dep].IsCore && !on[dep] {
					return apperror.BusinessRule(code + " needs " + dep)
				}
			}
		}
		for _, t := range in.Modules {
			if err := s.repo.UpsertFeature(tx, id, t.Code, t.Enabled); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, tx, "tenant.features", &id, "tenant", &id, in.Modules); err != nil {
			return err
		}
		out, err = s.repo.Features(tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.forgetTenant(id)
	return out, nil
}

// ----------------------------------------------------------------- plans --

func (s *Service) Plans(ctx context.Context) (out []model.Plan, err error) {
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		out, err = s.repo.ListPlans(tx)
		return err
	})
	if out == nil {
		out = []model.Plan{}
	}
	return
}

func (s *Service) CreatePlan(ctx context.Context, in model.CreatePlanRequest) (out []model.Plan, err error) {
	if err := checkLimits(in.Limits); err != nil {
		return nil, err
	}
	err = s.tx(ctx, func(tx *gorm.DB) error {
		if err := s.checkModules(tx, in.IncludedModules, true); err != nil {
			return err
		}
		id, err := s.repo.InsertPlan(tx, in)
		if err != nil {
			return err
		}
		if err := s.audit(ctx, tx, "plan.create", nil, "plan", &id, in); err != nil {
			return err
		}
		out, err = s.repo.ListPlans(tx)
		return err
	})
	return
}

// SetSubscription moves a tenant to a plan (the previous live subscription is
// cancelled). With apply_modules the plan's modules are switched on.
func (s *Service) SetSubscription(ctx context.Context, id uuid.UUID, in model.SetSubscriptionRequest) (*model.TenantDetail, error) {
	var out model.TenantDetail
	err := s.tx(ctx, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, id); err != nil {
			return err
		}
		plan, err := s.repo.PlanByCode(tx, in.PlanCode)
		if err != nil {
			return err
		}
		if !plan.IsActive {
			return apperror.BusinessRule("plan " + plan.Code + " is retired; choose an active plan")
		}
		var status any
		if in.Status != "" {
			status = in.Status
		}
		if err := s.repo.ChangePlan(tx, id, plan.Code, status, in.PeriodEnd, reqctx.From(ctx).UserID); err != nil {
			return err
		}
		if in.ApplyModules {
			for _, m := range plan.IncludedModules {
				if m == "retail_core" {
					continue
				}
				if err := s.repo.UpsertFeature(tx, id, m, true); err != nil {
					return err
				}
			}
		}
		if err := s.audit(ctx, tx, "tenant.subscription", &id, "plan", &plan.ID, in); err != nil {
			return err
		}
		return s.detail(tx, id, &out)
	})
	if err != nil {
		return nil, err
	}
	s.forgetTenant(id)
	return &out, nil
}

// ------------------------------------------------------ support sessions --

// OpenSupport starts a time-boxed session in which the admin works inside the
// tenant through the normal API (Back Office) with an all-permission role.
func (s *Service) OpenSupport(ctx context.Context, tenantID uuid.UUID, in model.OpenSupportRequest) (*model.SupportAccess, error) {
	rc := reqctx.From(ctx)
	minutes := in.Minutes
	if minutes == 0 {
		minutes = defaultSupportMinutes
	}
	var sess *model.SupportSession
	err := s.tx(ctx, func(tx *gorm.DB) error {
		var err error
		if sess, err = s.repo.OpenSupport(tx, tenantID, rc.UserID, strings.TrimSpace(in.Reason), minutes); err != nil {
			return err
		}
		return s.audit(ctx, tx, "support.open", &tenantID, "support_session", &sess.ID,
			map[string]any{"reason": in.Reason, "minutes": minutes})
	})
	if err != nil {
		return nil, err
	}
	s.members.Delete(modules.MembershipCacheKey(tenantID.String(), sess.Membership.String()))
	tok, err := s.tokens.IssueSupportAccess(rc.UserID, tenantID, sess.Membership, sess.ID, time.Until(sess.ExpiresAt))
	if err != nil {
		return nil, apperror.Internal(err)
	}
	return &model.SupportAccess{Session: *sess, AccessToken: tok}, nil
}

func (s *Service) EndSupport(ctx context.Context, id uuid.UUID, _ struct{}) (out *model.SupportSession, err error) {
	rc := reqctx.From(ctx)
	err = s.tx(ctx, func(tx *gorm.DB) error {
		cur, err := s.repo.GetSupport(tx, id)
		if err != nil {
			return err
		}
		if cur.AdminUserID != rc.UserID && rc.PlatformRole != "super_admin" {
			return apperror.Forbidden("only the admin who opened the session (or a super admin) can end it")
		}
		if out, err = s.repo.EndSupport(tx, id); err != nil {
			return err
		}
		return s.audit(ctx, tx, "support.end", &out.TenantID, "support_session", &id, nil)
	})
	if err == nil {
		s.members.Delete(modules.MembershipCacheKey(out.TenantID.String(), out.Membership.String()))
	}
	return
}

func (s *Service) SupportSessions(ctx context.Context, f model.SupportSessionFilter, p pagination.Params) ([]model.SupportSession, pagination.Meta, error) {
	return paged(ctx, s, p, func(tx *gorm.DB) ([]model.SupportSession, error) { return s.repo.ListSupport(tx, f, p) })
}

// --------------------------------------------------------------- devices --

func (s *Service) Terminals(ctx context.Context, tenantID uuid.UUID) (out []model.TerminalRow, err error) {
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		if _, err := s.repo.GetTenant(tx, tenantID); err != nil {
			return err
		}
		out, err = s.repo.Terminals(tx, tenantID)
		return err
	})
	if out == nil {
		out = []model.TerminalRow{}
	}
	return
}

// PairingCode issues a device pairing code for a tenant's terminal.
func (s *Service) PairingCode(ctx context.Context, tenantID, terminalID uuid.UUID) (any, error) {
	code, err := s.devices.PairingCodeFor(ctx, tenantID, terminalID)
	if err != nil {
		return nil, err
	}
	err = s.tx(ctx, func(tx *gorm.DB) error {
		return s.audit(ctx, tx, "device.pairing_code", &tenantID, "terminal", &terminalID, nil)
	})
	return code, err
}

func (s *Service) RevokeDevice(ctx context.Context, tenantID, deviceID uuid.UUID) (map[string]any, error) {
	rc := reqctx.From(ctx)
	var prefix string
	err := s.tx(ctx, func(tx *gorm.DB) error {
		var err error
		if prefix, err = s.repo.RevokeDevice(tx, rc.UserID, tenantID, deviceID); err != nil {
			return err
		}
		return s.audit(ctx, tx, "device.revoke", &tenantID, "device", &deviceID, nil)
	})
	if err != nil {
		return nil, err
	}
	s.devices.ForgetDeviceKey(prefix)
	return map[string]any{"id": deviceID, "revoked": true}, nil
}

// ----------------------------------------------------------------- audit --

func (s *Service) Audit(ctx context.Context, f model.AuditFilter, p pagination.Params) ([]model.AuditEntry, pagination.Meta, error) {
	return paged(ctx, s, p, func(tx *gorm.DB) ([]model.AuditEntry, error) { return s.repo.ListAudit(tx, f, p) })
}
