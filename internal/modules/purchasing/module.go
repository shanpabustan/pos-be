// Package purchasing: suppliers, purchase orders, goods receipts, supplier
// returns, suggested orders, inter-company documents and the royalty basis
// (Phase 4).
package purchasing

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/purchasing/repository"
	"golang-template-v3.2/internal/modules/purchasing/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module {
	return &Module{Service: service.New(deps.DB, repository.New())}
}

func (m *Module) Name() string { return "purchasing" }
