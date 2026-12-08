package middleware

import (
	"context"
	"slices"

	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/security"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// Platform roles (platform.platform_admins.role).
const (
	PlatformSuperAdmin = "super_admin"
	PlatformSupport    = "support"
	PlatformBilling    = "billing"
)

// PlatformResolver checks that a platform admin is still active and returns
// their role. Implemented by the platformadmin module.
type PlatformResolver interface {
	ResolvePlatformAdmin(ctx context.Context, userID uuid.UUID) (role string, err error)
}

// AuthenticatePlatform accepts only platform tokens (typ=platform). Tenant
// access tokens, user tokens and API keys are rejected, and platform tokens
// are rejected everywhere else by Authenticate.
func AuthenticatePlatform(tokens *security.TokenManager, resolver PlatformResolver) fiber.Handler {
	return func(c fiber.Ctx) error {
		raw, ok := bearer(c.Get(fiber.HeaderAuthorization))
		if !ok {
			return apperror.Unauthenticated("missing platform bearer token")
		}
		claims, err := tokens.Parse(raw)
		if err != nil || claims.Type != security.TokenPlatform {
			return apperror.Unauthenticated("invalid or expired platform token")
		}
		userID, _ := claims.UserID()
		role, err := resolver.ResolvePlatformAdmin(c.Context(), userID)
		if err != nil {
			return err
		}
		rc := RC(c)
		rc.Principal = reqctx.PrincipalPlatformAdmin
		rc.UserID = userID
		rc.PlatformRole = role
		return c.Next()
	}
}

// RequirePlatformRole passes when the admin has one of roles. super_admin
// always passes.
func RequirePlatformRole(roles ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		r := RC(c).PlatformRole
		if r == PlatformSuperAdmin || slices.Contains(roles, r) {
			return c.Next()
		}
		return apperror.Forbidden("this action needs platform role: " + joinRoles(roles))
	}
}

func joinRoles(roles []string) string {
	out := PlatformSuperAdmin
	for _, r := range roles {
		out += " or " + r
	}
	return out
}
