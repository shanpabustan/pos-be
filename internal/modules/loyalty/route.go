package loyalty

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	g := r.Tenant.Group("/loyalty", mw.RequireModule("loyalty"))
	view := g.With(mw.RequireAnyPermission("loyalty.manage", "crm.view", "sales.sell"))
	manage := g.With(mw.RequirePermission("loyalty.manage"))

	view.Get("/programs", httpx.Get(s.Programs))
	manage.Post("/programs", httpx.Body(s.CreateProgram, fiber.StatusCreated))
	view.Get("/accounts", httpx.Page(s.Accounts))
	view.Get("/accounts/:id", httpx.ID("id", s.Account))
	g.With(mw.RequireAnyPermission("loyalty.manage", "sales.sell")).Post("/accounts", httpx.Body(s.Enroll, fiber.StatusCreated))
	manage.Post("/accounts/:id/adjust", httpx.IDBody("id", s.Adjust, fiber.StatusOK))
	manage.Post("/expire", httpx.Body(s.Expire, fiber.StatusOK))
}
