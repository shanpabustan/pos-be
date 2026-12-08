package platform

import (
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	g := r.Tenant.Group("/tenant")
	g.Get("", m.ctl.Tenant)
	g.Get("/features", m.ctl.Features)
	g.Get("/settings", m.ctl.Settings)
	g.Get("/settings/:key", m.ctl.Setting)

	admin := g.With(middleware.RequirePermission("org.manage"))
	admin.Put("/settings/:key", m.ctl.PutSetting)
	admin.Delete("/settings/:key", m.ctl.DeleteSetting)
}
