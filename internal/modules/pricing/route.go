package pricing

import (
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	g := r.Tenant.Group("/pricing")
	manage := g.With(middleware.RequirePermission("pricing.manage"))
	sell := g.With(middleware.RequireAnyPermission("sales.sell", "pricing.manage", "catalog.view"))

	manage.Get("/price-lists", m.ctl.ListPriceLists)
	manage.Get("/price-lists/:id", m.ctl.GetPriceList)
	manage.Post("/price-lists", m.ctl.CreatePriceList)
	manage.Get("/price-lists/:id/assignments", m.ctl.ListAssignments)
	manage.Post("/price-lists/:id/assignments", m.ctl.Assign)
	manage.Get("/price-lists/:id/items", m.ctl.ListItems)
	manage.Post("/price-lists/:id/items", m.ctl.SetPrice)

	sell.Get("/resolve", m.ctl.Resolve)
	sell.Get("/discount-types", httpx.Get(m.Service.DiscountTypes))
	sell.Get("/promotions", httpx.Query(m.Service.Promotions))
	sell.Post("/quote", m.ctl.Quote)
}
