package auth

import (
	"time"

	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/apperror"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// RegisterRoutes — handlers run in argument order, so middleware goes first.
func (m *Module) RegisterRoutes(r modules.Routers) {
	// Brute-force protection on credential endpoints: 10/min per IP.
	strict := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(fiber.Ctx) error {
			return apperror.New(fiber.StatusTooManyRequests, apperror.CodeRateLimited, "too many attempts; try again later")
		},
	})

	pub := r.Public.Group("/auth")
	pub.Post("/login", strict, m.ctl.Login)
	pub.Post("/refresh", strict, m.ctl.Refresh)

	usr := r.User.Group("/auth")
	usr.Get("/me", m.ctl.Me)
	usr.Get("/tenants", m.ctl.Tenants)
	usr.Post("/switch-tenant", m.ctl.SwitchTenant)
}
