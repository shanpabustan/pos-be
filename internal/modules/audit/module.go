// Package audit: the change log written by app.tg_audit and the business
// event feed (voids, overrides, drawer operations, returns) — Phase 5.
package audit

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/audit/repository"
	"golang-template-v3.2/internal/modules/audit/service"
	"golang-template-v3.2/internal/shared/httpx"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module { return &Module{Service: service.New(deps.DB, repository.New())} }

func (m *Module) Name() string { return "audit" }

func (m *Module) RegisterRoutes(r modules.Routers) {
	g := r.Tenant.Group("/audit", mw.RequirePermission("audit.view"))
	g.Get("/logs", httpx.Page(m.Service.Log))
	g.Get("/business-events", httpx.Page(m.Service.Events))
}
