package sales

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	g := r.Tenant.Group("/sales")
	view := g.With(mw.RequireAnyPermission("sales.view", "sales.sell", "reports.view"))
	sell := g.With(mw.RequirePermission("sales.sell"))
	setup := g.With(mw.RequirePermission("sales.setup"))
	cash := g.With(mw.RequirePermission("cash.open_close"))
	fiscal := g.With(mw.RequirePermission("fiscal.reading"))

	// tenders
	view.Get("/tender-types", httpx.Get(s.Tenders))
	setup.Post("/tender-types", httpx.Body(s.CreateTender, created))
	setup.Put("/location-tenders", httpx.Body(s.SetLocationTender, ok))
	view.Get("/locations/:id/tenders", httpx.ID("id", s.LocationTenders))

	// cash sessions (shifts)
	view.Get("/cash-sessions", httpx.Page(s.Sessions))
	view.Get("/cash-sessions/:id", httpx.ID("id", s.Session))
	cash.Post("/cash-sessions", httpx.Body(s.OpenSession, created))
	g.With(mw.RequirePermission("cash.pay_in_out")).Post("/cash-sessions/:id/operations", httpx.IDBody("id", s.CashOperation, ok))
	cash.Post("/cash-sessions/:id/close", httpx.IDBody("id", s.CloseSession, ok))
	fiscal.Post("/cash-sessions/:id/x-reading", httpx.IDBody("id", s.XReading, created))

	// sales, voids, returns
	sell.Post("/sales", httpx.Body(s.PostSale, created))
	view.Get("/sales", httpx.Page(s.Sales))
	view.Get("/sales/:id", httpx.ID("id", s.Sale))
	g.With(mw.RequirePermission("sales.void")).Post("/sales/:id/void", httpx.IDBody("id", s.VoidSale, ok))
	g.With(mw.RequirePermission("sales.refund")).Post("/returns", httpx.Body(s.PostReturn, created))
	view.Get("/returns", httpx.Page(s.Returns))
	view.Get("/returns/:id", httpx.ID("id", s.Return))

	// offline terminals
	sell.Post("/sync", httpx.Body(s.Sync, ok))

	// fiscal
	view.Get("/terminals/:id/fiscal-counters", httpx.ID("id", s.FiscalCounters))
	fiscal.Post("/terminals/:id/z-reading", httpx.IDBody("id", s.ZReading, created))
	view.Get("/readings", httpx.Page(s.Readings))
}
