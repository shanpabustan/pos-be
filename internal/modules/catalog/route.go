package catalog

import (
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	g := r.Tenant.Group("/catalog")
	view := g.With(middleware.RequireAnyPermission("catalog.view", "catalog.manage", "sales.sell"))
	manage := g.With(middleware.RequirePermission("catalog.manage"))

	view.Get("/products", m.ctl.ListProducts)
	view.Get("/products/:id", m.ctl.GetProduct)
	manage.Post("/products", m.ctl.CreateProduct)
	manage.Patch("/products/:id", m.ctl.UpdateProduct)
	manage.Post("/products/:id/variants", m.ctl.AddVariant)

	view.Get("/uoms", m.ctl.Uoms)
	view.Get("/categories", m.ctl.Categories)
	view.Get("/tax-categories", httpx.Get(m.Sites.TaxCategories))

	// Site products: what each site carries and may sell (catalog.assortments).
	view.Get("/locations/:id/products", m.siteProducts)
	view.Get("/assortments", httpx.Page(m.Sites.Assortments))
	manage.Put("/assortments", httpx.Body(m.Sites.SetAssortments, fiber.StatusOK))
	manage.Delete("/assortments/:id", httpx.IDBody("id", m.Sites.ResetAssortment, fiber.StatusOK))

	// POS hot paths (static route before /changes/:entity)
	view.Get("/scan/:barcode", m.ctl.Scan)
	view.Get("/changes/availability", m.availability)
	view.Get("/changes/:entity", m.ctl.Changes)
}

func (m *Module) siteProducts(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	return httpx.Page(m.Sites.SiteProducts(id))(c)
}

// availability  GET /catalog/changes/availability?location_id=&since=&limit=
func (m *Module) availability(c fiber.Ctx) error {
	loc, err := httpx.OptionalUUIDQuery(c, "location_id")
	if err != nil {
		return err
	}
	if loc == nil {
		return apperror.BadRequest("location_id is required")
	}
	out, err := m.Sites.AvailabilityFeed(c.Context(), *loc, fiber.Query[int64](c, "since", 0), fiber.Query[int](c, "limit", 500))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
