// Package sales: tenders, cash sessions, sales, voids, returns, offline sync
// and fiscal readings (Phase 3).
package sales

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/sales/repository"
	"golang-template-v3.2/internal/modules/sales/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module {
	return &Module{Service: service.New(deps.DB, repository.New())}
}

func (m *Module) Name() string { return "sales" }
