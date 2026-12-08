// Package utility: dev-only helpers (password hashing). Credential encryption
// stays in the template (pkg/services/data_encryption).
// app/routes.go mounts it only when ENABLE_UTILITY_ROUTES=true.
package utility

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/utility/controller"
	"golang-template-v3.2/internal/modules/utility/service"
)

type Module struct{ ctl *controller.Controller }

func New(_ modules.Deps) *Module { return &Module{ctl: controller.New(service.New())} }

func (m *Module) Name() string { return "utility" }
