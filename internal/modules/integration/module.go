// Package integration: webhooks, external id mapping, CSV imports and the
// Idempotency-Key store (Phase 5). The outbox relay runs in cmd/worker.
package integration

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/integration/repository"
	"golang-template-v3.2/internal/modules/integration/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module {
	return &Module{Service: service.New(deps.DB, repository.New(), deps.Config.SecretKey)}
}

func (m *Module) Name() string { return "integration" }
