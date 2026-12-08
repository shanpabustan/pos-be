// Package devices: POS device pairing (one-time codes -> device keys), the
// device boot endpoint and cashier sign-in on a device (password or PIN).
package devices

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/devices/service"
)

type Module struct{ Service *service.Service }

func New(deps modules.Deps) *Module { return &Module{Service: service.New(deps)} }

func (m *Module) Name() string { return "devices" }
