// Package fnb: food & beverage — floor, tabs, kitchen display, reservations
// (Phase 7). Mounted for every tenant, usable when module 'fnb' is enabled.
package fnb

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/fnb/repository"
	"golang-template-v3.2/internal/modules/fnb/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module { return &Module{Service: service.New(deps.DB, repository.New())} }

func (m *Module) Name() string { return "fnb" }
