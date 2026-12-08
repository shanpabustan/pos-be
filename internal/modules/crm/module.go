// Package crm: customers and customer groups (Phase 3); loyalty and stored
// value join in Phase 4.
package crm

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/crm/repository"
	"golang-template-v3.2/internal/modules/crm/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module {
	return &Module{Service: service.New(deps.DB, repository.New())}
}

func (m *Module) Name() string { return "crm" }
