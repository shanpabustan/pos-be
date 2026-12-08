// Package reporting: daily sales / tender / stock reports (Phase 6).
package reporting

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/reporting/repository"
	"golang-template-v3.2/internal/modules/reporting/service"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module { return &Module{Service: service.New(deps.DB, repository.New())} }

func (m *Module) Name() string { return "reporting" }

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	g := r.Tenant.Group("/reports", mw.RequirePermission("reports.view"))
	g.Get("/daily-sales", httpx.Page(s.Sales))
	g.Get("/daily-tenders", httpx.Page(s.Tenders))
	g.Get("/stock-snapshot", httpx.Page(s.Stock))
	g.Post("/refresh", httpx.Body(s.Refresh, fiber.StatusOK))
}
