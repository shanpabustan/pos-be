// Package iam: tenant roles, role permissions, memberships and role
// assignments on org subtrees. (Creating global users / invitations needs the
// platform pool and belongs in a provisioning flow.)
package iam

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/iam/controller"
	"golang-template-v3.2/internal/modules/iam/repository"
	"golang-template-v3.2/internal/modules/iam/service"
)

type Module struct {
	Service *service.Service
	ctl     *controller.Controller
}

func New(deps modules.Deps) *Module {
	svc := service.New(deps, repository.New())
	return &Module{Service: svc, ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "iam" }
