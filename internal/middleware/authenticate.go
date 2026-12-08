package middleware

import (
	"context"
	"strings"

	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

const APIKeyHeader = "X-API-Key"

// Resolver turns verified credentials into tenant context. Implemented by the
// auth module (it owns the SQL); middleware only orchestrates.
type Resolver interface {
	// ResolveMembership loads membership status, permissions, enabled modules
	// and location scope. It must fail when the membership, user or tenant
	// is not active.
	ResolveMembership(ctx context.Context, tenantID, userID, membershipID uuid.UUID) (*reqctx.RequestContext, error)
	// ResolveAPIKey authenticates a machine client by its "<prefix>.<secret>" key.
	ResolveAPIKey(ctx context.Context, rawKey string) (*reqctx.RequestContext, error)
}

// Authenticate accepts either "Authorization: Bearer <jwt>" (users) or
// "X-API-Key: <key>" (integrations) and fills the request context.
//
//   - typ=access  -> tenant-bound: tenant, membership, permissions, scope
//   - typ=user    -> identity only (tenant selection endpoints)
//   - typ=refresh -> rejected here (only /auth/refresh accepts it, in the body)
func Authenticate(tokens *security.TokenManager, resolver Resolver) fiber.Handler {
	return func(c fiber.Ctx) error {
		rc := RC(c)

		if key := strings.TrimSpace(c.Get(APIKeyHeader)); key != "" {
			resolved, err := resolver.ResolveAPIKey(c.Context(), key)
			if err != nil {
				return err
			}
			mergeInto(rc, resolved)
			rc.Principal = reqctx.PrincipalAPIClient
			return c.Next()
		}

		raw, ok := bearer(c.Get(fiber.HeaderAuthorization))
		if !ok {
			return apperror.Unauthenticated("missing bearer token or API key")
		}
		claims, err := tokens.Parse(raw)
		if err != nil {
			return apperror.Unauthenticated("invalid or expired token")
		}
		userID, _ := claims.UserID()
		rc.Principal = reqctx.PrincipalUser
		rc.UserID = userID

		switch claims.Type {
		case security.TokenUser:
			return c.Next()
		case security.TokenAccess:
			if claims.TenantID == nil || claims.MembershipID == nil {
				return apperror.Unauthenticated("access token has no tenant")
			}
			resolved, err := resolver.ResolveMembership(c.Context(), *claims.TenantID, userID, *claims.MembershipID)
			if err != nil {
				return err
			}
			mergeInto(rc, resolved)
			rc.SupportSessionID = claims.SupportSessionID
			return c.Next()
		default:
			return apperror.Unauthenticated("this token type cannot be used here")
		}
	}
}

// RequireTenant rejects identity-only tokens on tenant endpoints.
func RequireTenant() fiber.Handler {
	return func(c fiber.Ctx) error {
		if !RC(c).HasTenant() {
			return apperror.Unauthenticated("select a tenant first (POST /api/v1/auth/switch-tenant)")
		}
		return c.Next()
	}
}

func bearer(h string) (string, bool) {
	const p = "Bearer "
	if len(h) > len(p) && strings.EqualFold(h[:len(p)], p) {
		return strings.TrimSpace(h[len(p):]), true
	}
	return "", false
}

// mergeInto copies the resolved tenant fields into the request's rc, keeping
// the fields the middleware already owns (RequestID, Principal, UserID).
func mergeInto(dst, src *reqctx.RequestContext) {
	dst.TenantID = src.TenantID
	dst.MembershipID = src.MembershipID
	dst.APIClientID = src.APIClientID
	dst.ScopeOrgUnitID = src.ScopeOrgUnitID
	dst.DefaultLocationID = src.DefaultLocationID
	dst.LocationScope = src.LocationScope
	dst.Permissions = src.Permissions
	dst.Modules = src.Modules
}
