package purchasing

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	g := r.Tenant.Group("/purchasing")
	view := g.With(mw.RequireAnyPermission("purchasing.manage", "purchasing.approve", "purchasing.receive", "reports.view"))
	manage := g.With(mw.RequirePermission("purchasing.manage"))
	receive := g.With(mw.RequireAnyPermission("purchasing.receive", "purchasing.manage"))

	view.Get("/suppliers", httpx.Page(s.Suppliers))
	view.Get("/suppliers/:id", httpx.ID("id", s.Supplier))
	manage.Post("/suppliers", httpx.Body(s.CreateSupplier, created))
	manage.Patch("/suppliers/:id", httpx.IDBody("id", s.UpdateSupplier, ok))
	view.Get("/supplier-items", httpx.Page(s.SupplierItems))
	manage.Post("/supplier-items", httpx.Body(s.SetSupplierItem, created))

	view.Get("/purchase-orders", httpx.Page(s.POs))
	view.Get("/purchase-orders/:id", httpx.ID("id", s.PO))
	manage.Post("/purchase-orders", httpx.Body(s.CreatePO, created))
	for _, action := range []string{"submit", "send", "cancel", "close"} {
		manage.Post("/purchase-orders/:id/"+action, httpx.IDBody("id", s.TransitionPO(action), ok))
	}
	g.With(mw.RequireAnyPermission("purchasing.approve", "purchasing.manage")).
		Post("/purchase-orders/:id/approve", httpx.IDBody("id", s.TransitionPO("approve"), ok))
	manage.Post("/suggested-orders", httpx.Body(s.SuggestOrders, created))

	view.Get("/goods-receipts", httpx.Page(s.Receipts))
	view.Get("/goods-receipts/:id", httpx.ID("id", s.Receipt))
	receive.Post("/goods-receipts", httpx.Body(s.CreateReceipt, created))
	receive.Post("/goods-receipts/:id/post", httpx.IDBody("id", s.PostReceipt, ok))

	view.Get("/supplier-returns/:id", httpx.ID("id", s.SupplierReturn))
	receive.Post("/supplier-returns", httpx.Body(s.CreateSupplierReturn, created))
	receive.Post("/supplier-returns/:id/post", httpx.IDBody("id", s.PostSupplierReturn, ok))

	view.Get("/intercompany-documents", httpx.Page(s.Intercompany))
	g.With(mw.RequireAnyPermission("reports.view", "purchasing.manage")).Get("/franchise-sales-basis", httpx.Page(s.RoyaltyBasis))
}
