// Package auth: login, tenant selection, token refresh, and the credential
// resolver behind middleware.Authenticate.
package auth

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/auth/controller"
	"golang-template-v3.2/internal/modules/auth/repository"
	"golang-template-v3.2/internal/modules/auth/service"
)

type Module struct {
	Service *service.Service // exported: the app wires it into middleware.Authenticate
	ctl     *controller.Controller
}

func New(deps modules.Deps) *Module {
	svc := service.New(deps, repository.New())
	return &Module{Service: svc, ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "auth" }
