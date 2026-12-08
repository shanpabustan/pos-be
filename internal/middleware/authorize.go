package middleware

import (
	"golang-template-v3.2/internal/shared/apperror"

	"github.com/gofiber/fiber/v3"
)

// RequirePermission gates a route on a permission code held anywhere in the
// tenant. Services still call authz.RequireAt for the specific org node.
func RequirePermission(perms ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		rc := RC(c)
		for _, p := range perms {
			if !rc.Can(p) {
				return apperror.Forbidden("missing permission '" + p + "'")
			}
		}
		return c.Next()
	}
}

// RequireAnyPermission passes when at least one of perms is held.
func RequireAnyPermission(perms ...string) fiber.Handler {
	return func(c fiber.Ctx) error {
		rc := RC(c)
		for _, p := range perms {
			if rc.Can(p) {
				return c.Next()
			}
		}
		return apperror.Forbidden("missing one of the required permissions")
	}
}

// RequireModule gates a route on a tenant feature module
// (platform.tenant_features), e.g. "lot_tracking", "fnb", "loyalty".
func RequireModule(code string) fiber.Handler {
	return func(c fiber.Ctx) error {
		if !RC(c).HasModule(code) {
			return apperror.FeatureDisabled(code)
		}
		return c.Next()
	}
}
