package crm

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

// RegisterRoutes binds HTTP directly to the service through httpx adapters
// (this module has no hand-written controller logic).
func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	g := r.Tenant.Group("/crm")
	view := g.With(mw.RequireAnyPermission("crm.view", "crm.manage", "sales.sell"))
	manage := g.With(mw.RequirePermission("crm.manage"))

	view.Get("/customer-groups", httpx.Get(s.Groups))
	manage.Post("/customer-groups", httpx.Body(s.CreateGroup, fiber.StatusCreated))
	view.Get("/customers", httpx.Page(s.Customers))
	view.Get("/customers/:id", httpx.ID("id", s.Customer))
	g.With(mw.RequireAnyPermission("crm.manage", "sales.sell")).
		Post("/customers", httpx.Body(s.CreateCustomer, fiber.StatusCreated)) // cashiers can sign up customers
	manage.Patch("/customers/:id", httpx.IDBody("id", s.UpdateCustomer, fiber.StatusOK))
	manage.Post("/customers/:id/anonymize", httpx.IDBody("id", s.Anonymize, fiber.StatusOK))
}
