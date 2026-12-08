// Package loyalty: loyalty programs, accounts and the points ledger (Phase 4).
package loyalty

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/loyalty/repository"
	"golang-template-v3.2/internal/modules/loyalty/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module { return &Module{Service: service.New(deps.DB, repository.New())} }

func (m *Module) Name() string { return "loyalty" }
