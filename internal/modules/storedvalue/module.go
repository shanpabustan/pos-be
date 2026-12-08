// Package storedvalue: gift cards and store credit (Phase 4).
package storedvalue

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/storedvalue/repository"
	"golang-template-v3.2/internal/modules/storedvalue/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module { return &Module{Service: service.New(deps.DB, repository.New())} }

func (m *Module) Name() string { return "storedvalue" }
