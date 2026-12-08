package fnb

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	g := r.Tenant.Group("/fnb", mw.RequireModule("fnb"))
	view := g.With(mw.RequireAnyPermission("fnb.serve", "fnb.kitchen", "fnb.manage"))
	serve := g.With(mw.RequirePermission("fnb.serve"))
	kitchen := g.With(mw.RequireAnyPermission("fnb.kitchen", "fnb.serve"))
	manage := g.With(mw.RequirePermission("fnb.manage"))

	// floor
	view.Get("/areas", httpx.Query(s.Areas))
	manage.Post("/areas", httpx.Body(s.CreateArea, created))
	view.Get("/tables", httpx.Query(s.Tables))
	manage.Post("/tables", httpx.Body(s.CreateTable, created))
	serve.Patch("/tables/:id/status", httpx.IDBody("id", s.SetTableStatus, ok))
	view.Get("/stations", httpx.Query(s.Stations))
	manage.Post("/stations", httpx.Body(s.CreateStation, created))

	// tabs
	view.Get("/orders", httpx.Page(s.Orders))
	view.Get("/orders/:id", httpx.ID("id", s.Order))
	serve.Post("/orders", httpx.Body(s.OpenOrder, created))
	serve.Post("/orders/:id/items", httpx.IDBody("id", s.AddItems, ok))
	serve.Post("/orders/:id/fire", httpx.IDBody("id", s.Fire, ok))
	serve.Post("/orders/:id/cancel", httpx.IDBody("id", s.Cancel, ok))
	g.With(mw.RequirePermission("fnb.serve"), mw.RequirePermission("sales.sell")).
		Post("/orders/:id/close", httpx.IDBody("id", s.Close, ok))
	serve.Post("/items/:id/void", httpx.IDBody("id", s.VoidItem, ok))

	// kitchen display
	kitchen.Get("/kitchen-tickets", httpx.Query(s.Tickets))
	kitchen.Post("/kitchen-tickets/:id/status", httpx.IDBody("id", s.SetTicketStatus, ok))

	// reservations
	view.Get("/reservations", httpx.Query(s.Reservations))
	serve.Post("/reservations", httpx.Body(s.CreateReservation, created))
	serve.Patch("/reservations/:id/status", httpx.IDBody("id", s.SetReservationStatus, ok))
	serve.Post("/reservations/:id/seat", httpx.IDBody("id", s.Seat, ok))
}
