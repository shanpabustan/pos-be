// Package inventory: stock ledger and balances, lots/serials, adjustments,
// transfers, counts, reservations and replenishment (Phase 2).
package inventory

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/inventory/controller"
	"golang-template-v3.2/internal/modules/inventory/repository"
	"golang-template-v3.2/internal/modules/inventory/service"
)

type Module struct {
	// Service is exported for modules that hold stock in their own
	// transaction (ReserveTx / ReleaseTx).
	Service *service.Service
	ctl     *controller.Controller
}

func New(deps modules.Deps) *Module {
	svc := service.New(deps.DB, repository.New())
	return &Module{Service: svc, ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "inventory" }
