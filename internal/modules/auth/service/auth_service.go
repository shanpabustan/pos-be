// Package service implements login, tenant switching, token refresh, and the
// middleware.Resolver used on every authenticated request.
package service

import (
	"context"
	"strings"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/auth/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Repository is what the service needs from storage. Declared here (by the
// consumer) so tests can pass a fake.
type Repository interface {
	FindCredential(tx *gorm.DB, email string) (*model.UserCredential, error)
	FindUser(tx *gorm.DB, id uuid.UUID) (*model.User, error)
	TouchLastLogin(tx *gorm.DB, id uuid.UUID) error
	ListMemberships(tx *gorm.DB, userID uuid.UUID) ([]model.MembershipOption, error)
	FindMembershipInTenant(tx *gorm.DB, userID, tenantID uuid.UUID) (*model.MembershipOption, error)
	FindMembershipBySlug(tx *gorm.DB, userID uuid.UUID, slug string) (*model.MembershipOption, error)
	ResolveMembership(tx *gorm.DB, membershipID, userID uuid.UUID) (*model.ResolvedMembership, error)
	FindAPIKey(tx *gorm.DB, prefix string) (*model.APIKeyRecord, error)
	APIClientScope(tx *gorm.DB, orgUnitID uuid.UUID) (*model.TenantScopeExtras, error)
	TouchAPIKey(tx *gorm.DB, tenantID, keyID uuid.UUID) error
}

type Service struct {
	db       *database.DB
	repo     Repository
	tokens   *security.TokenManager
	members  *cache.TTL[string, *reqctx.RequestContext]
	apiKeys  *cache.TTL[string, *reqctx.RequestContext]
	dummyPwd string
}

func New(deps modules.Deps, repo Repository) *Service {
	// A real hash to verify against when the email is unknown, so response
	// time doesn't reveal which emails exist.
	dummy, _ := security.HashPassword(uuid.NewString())
	return &Service{
		db:       deps.DB,
		repo:     repo,
		tokens:   deps.Tokens,
		members:  deps.Memberships,
		apiKeys:  cache.NewTTL[string, *reqctx.RequestContext](deps.Config.MembershipCacheTTL),
		dummyPwd: dummy,
	}
}

var errBadCredentials = apperror.Unauthenticated("invalid email or password")

func (s *Service) Login(ctx context.Context, in model.LoginRequest) (*model.LoginResponse, error) {
	var out model.LoginResponse
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		cred, err := s.repo.FindCredential(tx, strings.TrimSpace(in.Email))
		if err != nil {
			return err
		}
		if cred == nil || cred.PasswordHash == nil {
			_, _ = security.VerifyPassword(s.dummyPwd, in.Password)
			return errBadCredentials
		}
		ok, err := security.VerifyPassword(*cred.PasswordHash, in.Password)
		if err != nil || !ok {
			return errBadCredentials
		}
		if cred.Status != "active" {
			return apperror.Forbidden("account is " + cred.Status)
		}
		if err := s.repo.TouchLastLogin(tx, cred.ID); err != nil {
			return err
		}
		user, err := s.repo.FindUser(tx, cred.ID)
		if err != nil {
			return err
		}
		out.User = *user
		if out.Memberships, err = s.repo.ListMemberships(tx, cred.ID); err != nil {
			return err
		}
		if out.Memberships == nil {
			out.Memberships = []model.MembershipOption{}
		}

		var chosen *model.MembershipOption
		switch {
		case in.TenantSlug != "":
			if chosen, err = s.repo.FindMembershipBySlug(tx, cred.ID, in.TenantSlug); err != nil {
				return apperror.Forbidden("you are not an active member of that tenant")
			}
		case len(out.Memberships) == 1:
			chosen = &out.Memberships[0]
		}
		if chosen != nil {
			pair, err := s.issuePair(cred.ID, chosen.TenantID, chosen.MembershipID)
			if err != nil {
				return err
			}
			out.Session = pair
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.UserToken, err = s.tokens.IssueUser(out.User.ID)
	return &out, err
}

func (s *Service) Tenants(ctx context.Context) ([]model.MembershipOption, error) {
	rc := reqctx.From(ctx)
	var out []model.MembershipOption
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		out, err = s.repo.ListMemberships(tx, rc.UserID)
		return err
	})
	if out == nil {
		out = []model.MembershipOption{}
	}
	return out, err
}

func (s *Service) SwitchTenant(ctx context.Context, in model.SwitchTenantRequest) (*model.TokenPair, error) {
	rc := reqctx.From(ctx)
	var m *model.MembershipOption
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		m, err = s.repo.FindMembershipInTenant(tx, rc.UserID, in.TenantID)
		return err
	})
	if err != nil {
		return nil, apperror.Forbidden("you are not an active member of that tenant")
	}
	return s.issuePair(rc.UserID, m.TenantID, m.MembershipID)
}

// Refresh re-checks that the membership is still active before issuing.
func (s *Service) Refresh(ctx context.Context, in model.RefreshRequest) (*model.TokenPair, error) {
	claims, err := s.tokens.Parse(in.RefreshToken)
	if err != nil || claims.Type != security.TokenRefresh || claims.TenantID == nil {
		return nil, apperror.Unauthenticated("invalid or expired refresh token")
	}
	userID, _ := claims.UserID()
	var m *model.MembershipOption
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		m, err = s.repo.FindMembershipInTenant(tx, userID, *claims.TenantID)
		return err
	})
	if err != nil {
		return nil, apperror.Unauthenticated("membership is no longer active")
	}
	return s.issuePair(userID, m.TenantID, m.MembershipID)
}

func (s *Service) Me(ctx context.Context) (*model.MeResponse, error) {
	rc := reqctx.From(ctx)
	var out model.MeResponse
	err := s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		u, err := s.repo.FindUser(tx, rc.UserID)
		if err != nil {
			return err
		}
		out.User = *u
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rc.HasTenant() {
		out.TenantID, out.MembershipID = &rc.TenantID, &rc.MembershipID
		out.LocationScope = rc.LocationScope
		out.Permissions = keys(rc.Permissions)
		out.Modules = keys(rc.Modules)
		out.SupportSessionID = rc.SupportSessionID
	}
	return &out, nil
}

func (s *Service) issuePair(userID, tenantID, membershipID uuid.UUID) (*model.TokenPair, error) {
	access, err := s.tokens.IssueAccess(userID, tenantID, membershipID)
	if err != nil {
		return nil, err
	}
	refresh, err := s.tokens.IssueRefresh(userID, tenantID, membershipID)
	if err != nil {
		return nil, err
	}
	return &model.TokenPair{AccessToken: access, RefreshToken: refresh, TenantID: tenantID, MembershipID: membershipID}, nil
}

// ---------------------------------------------------------------- Resolver --

// ResolveMembership implements middleware.Resolver (cached for MembershipCacheTTL).
func (s *Service) ResolveMembership(ctx context.Context, tenantID, userID, membershipID uuid.UUID) (*reqctx.RequestContext, error) {
	key := modules.MembershipCacheKey(tenantID.String(), membershipID.String())
	if rc, ok := s.members.Get(key); ok && rc.UserID == userID {
		return rc, nil
	}
	scope := database.Scope{TenantID: tenantID, UserID: userID.String(), LocationScope: ""}
	var r *model.ResolvedMembership
	err := s.db.WithScope(ctx, scope, true, func(tx *gorm.DB) error {
		var err error
		r, err = s.repo.ResolveMembership(tx, membershipID, userID)
		return err
	})
	if err != nil {
		if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeNotFound {
			return nil, apperror.Unauthenticated("membership, user or tenant is not active")
		}
		return nil, err
	}
	rc := &reqctx.RequestContext{
		UserID:            userID,
		TenantID:          tenantID,
		MembershipID:      r.MembershipID,
		DefaultLocationID: r.DefaultLocationID,
		LocationScope:     r.LocationScope,
		Permissions:       set(r.Permissions),
		Modules:           set(r.Modules),
	}
	s.members.Set(key, rc)
	return rc, nil
}

// ResolveAPIKey implements middleware.Resolver for machine clients.
func (s *Service) ResolveAPIKey(ctx context.Context, rawKey string) (*reqctx.RequestContext, error) {
	cacheKey := security.HashAPIKey(rawKey)
	if rc, ok := s.apiKeys.Get(cacheKey); ok {
		return rc, nil
	}
	prefix, err := security.SplitAPIKey(rawKey)
	if err != nil {
		return nil, apperror.Unauthenticated("malformed API key")
	}
	var k *model.APIKeyRecord
	err = s.db.PlatformTx(ctx, func(tx *gorm.DB) error {
		var err error
		if k, err = s.repo.FindAPIKey(tx, prefix); err != nil || k == nil {
			return err
		}
		return s.repo.TouchAPIKey(tx, k.TenantID, k.KeyID)
	})
	if err != nil {
		return nil, err
	}
	if k == nil || !security.APIKeyMatches(rawKey, k.KeyHash) {
		return nil, apperror.Unauthenticated("invalid API key")
	}
	if k.TenantStatus != "active" && k.TenantStatus != "trial" {
		return nil, apperror.New(403, apperror.CodeTenantInactive, "tenant is "+k.TenantStatus)
	}

	var extras *model.TenantScopeExtras
	err = s.db.WithScope(ctx, database.Scope{TenantID: k.TenantID}, true, func(tx *gorm.DB) error {
		var err error
		extras, err = s.repo.APIClientScope(tx, k.OrgUnitID)
		return err
	})
	if err != nil {
		return nil, err
	}
	rc := &reqctx.RequestContext{
		APIClientID:    k.APIClientID,
		ScopeOrgUnitID: k.OrgUnitID,
		TenantID:       k.TenantID,
		LocationScope:  extras.LocationScope,
		Permissions:    set(k.Scopes),
		Modules:        set(extras.Modules),
	}
	s.apiKeys.Set(cacheKey, rc)
	return rc, nil
}

func set(csv string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, p := range strings.Split(csv, ",") {
		if p = strings.TrimSpace(p); p != "" {
			m[p] = struct{}{}
		}
	}
	return m
}

func keys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
