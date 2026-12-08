// Package platform: the current tenant's profile, feature modules and
// key/value settings (e.g. inventory.allow_negative_stock).
package platform

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/platform/controller"
	"golang-template-v3.2/internal/modules/platform/repository"
	"golang-template-v3.2/internal/modules/platform/service"
)

type Module struct {
	Service *service.Service
	ctl     *controller.Controller
}

func New(deps modules.Deps) *Module {
	svc := service.New(deps.DB, repository.New())
	return &Module{Service: svc, ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "platform" }
