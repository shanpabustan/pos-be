package storedvalue

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	g := r.Tenant.Group("/stored-value")
	view := g.With(mw.RequireAnyPermission("stored_value.manage", "sales.sell"))
	manage := g.With(mw.RequirePermission("stored_value.manage"))

	view.Get("/accounts", httpx.Page(s.Accounts)) // POS: look up a card by account_no
	view.Get("/accounts/:id", httpx.ID("id", s.Account))
	manage.Post("/accounts", httpx.Body(s.Issue, created))
	manage.Post("/accounts/:id/load", httpx.IDBody("id", s.Load, ok))
	manage.Post("/accounts/:id/adjust", httpx.IDBody("id", s.Adjust, ok))
	manage.Patch("/accounts/:id/status", httpx.IDBody("id", s.SetStatus, ok))
}
