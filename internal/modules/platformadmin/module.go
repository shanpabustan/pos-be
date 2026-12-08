// Package platformadmin: the platform console API (/api/v1/platform) for
// super admins: tenants, provisioning, plans and modules, support sessions,
// POS device pairing, console admins and the console audit log.
package platformadmin

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/platformadmin/service"
)

type Module struct {
	Service *service.Service
	deps    modules.Deps
}

func New(deps modules.Deps, devices service.Devices) *Module {
	return &Module{Service: service.New(deps, devices), deps: deps}
}

func (m *Module) Name() string { return "platformadmin" }
