package org

import (
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	g := r.Tenant.Group("/org")
	manage := g.With(middleware.RequirePermission("org.manage"))

	// Org tree (reads: any member; writes: org.manage at the node, checked in service)
	g.Get("/units", m.ctl.ListOrgUnits)
	g.Get("/units/:id", m.ctl.GetOrgUnit)
	manage.Post("/units", m.ctl.CreateOrgUnit)
	manage.Patch("/units/:id", m.ctl.UpdateOrgUnit)
	manage.Post("/units/:id/move", m.ctl.MoveOrgUnit)

	g.Get("/legal-entities", m.ctl.ListLegalEntities)
	manage.Post("/legal-entities", m.ctl.CreateLegalEntity)

	// Locations are filtered to the caller's location scope.
	g.Get("/locations", m.ctl.ListLocations)
	g.Get("/locations/:id", m.ctl.GetLocation)
	manage.Post("/locations", m.ctl.CreateLocation)
	manage.Patch("/locations/:id", m.ctl.UpdateLocation)

	g.Get("/locations/:id/terminals", m.ctl.ListTerminals)
	manage.Post("/locations/:id/terminals", m.ctl.CreateTerminal)
	manage.Patch("/terminals/:id", m.ctl.UpdateTerminal)
	g.Get("/terminals/:id/sequence-blocks", m.ctl.ListBlocks)

	// Document numbering. Blocks are reserved by POS terminals for offline use.
	manage.Get("/document-sequences", m.ctl.ListSequences)
	manage.Post("/document-sequences", m.ctl.CreateSequence)
	g.With(middleware.RequirePermission("sales.sell")).
		Post("/document-sequences/:id/blocks", m.ctl.ReserveBlock)
}
