package iam

import (
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	g := r.Tenant.Group("/iam", middleware.RequirePermission("iam.manage"))

	g.Get("/permissions", m.ctl.Permissions)

	g.Get("/roles", m.ctl.Roles)
	g.Get("/roles/:id", m.ctl.Role)
	g.Post("/roles", m.ctl.CreateRole)
	g.Patch("/roles/:id", m.ctl.UpdateRole)
	g.Put("/roles/:id/permissions", m.ctl.SetRolePermissions)

	g.Get("/memberships", m.ctl.Memberships)
	g.Get("/memberships/:id", m.ctl.Membership)
	g.Post("/memberships", httpx.Body(m.Service.CreateMembership, fiber.StatusCreated))
	g.Patch("/memberships/:id", m.ctl.UpdateMembership)
	g.Get("/memberships/:id/roles", m.ctl.Assignments)
	g.Post("/memberships/:id/roles", m.ctl.AssignRole)
	g.Delete("/memberships/:id/roles/:assignmentId", m.ctl.RevokeRole)
}
