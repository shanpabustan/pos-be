package inventory

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	c := m.ctl
	g := r.Tenant.Group("/inventory")
	view := g.With(mw.RequireAnyPermission("inventory.view", "inventory.adjust", "inventory.transfer", "inventory.count"))
	adjust := g.With(mw.RequirePermission("inventory.adjust"))
	transfer := g.With(mw.RequirePermission("inventory.transfer"))
	count := g.With(mw.RequirePermission("inventory.count"))
	lots := adjust.With(mw.RequireModule("lot_tracking"))
	serials := adjust.With(mw.RequireModule("serial_tracking"))

	view.Get("/balances", c.Balances)
	view.Get("/movements", c.Movements)

	view.Get("/reason-codes", c.ReasonCodes)
	adjust.Post("/reason-codes", c.CreateReasonCode)
	view.Get("/lots", c.Lots)
	lots.Post("/lots", c.CreateLot)
	lots.Patch("/lots/:id/status", c.SetLotStatus)
	view.Get("/expiring-lots", c.ExpiringLots)
	view.Get("/serials", c.Serials)
	serials.Post("/serials", c.RegisterSerials)

	view.Get("/adjustments", c.Adjustments)
	view.Get("/adjustments/:id", c.Adjustment)
	adjust.Post("/adjustments", c.CreateAdjustment)
	adjust.Post("/adjustments/:id/post", c.PostAdjustment)
	adjust.Post("/adjustments/:id/reverse", c.ReverseAdjustment)

	view.Get("/transfers", c.Transfers)
	view.Get("/transfers/:id", c.Transfer)
	transfer.Post("/transfers", c.CreateTransfer)
	transfer.Post("/transfers/:id/ship", c.ShipTransfer)
	transfer.Post("/transfers/:id/receive", c.ReceiveTransfer)
	transfer.Post("/transfers/:id/cancel", c.CancelTransfer)

	view.Get("/counts", c.Counts)
	view.Get("/counts/:id", c.Count)
	count.Post("/counts", c.CreateCount)
	count.Post("/counts/:id/start", c.StartCount)
	count.Put("/counts/:id/entries", c.EnterCounts)
	count.Post("/counts/:id/submit", c.SubmitCount)
	count.Post("/counts/:id/post", c.PostCount)
	count.Post("/counts/:id/cancel", c.CancelCount)

	view.Get("/reservations", c.Reservations)
	adjust.Post("/reservations", c.Reserve)
	adjust.Post("/reservations/:id/release", c.Release)

	view.Get("/replenishment-rules", c.Rules)
	adjust.Put("/replenishment-rules", c.UpsertRule)
	view.Get("/replenishment-status", c.ReplenishmentStatus)
}
