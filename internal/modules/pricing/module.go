// Package pricing: price lists, assignments down the org tree, dated price
// items, price resolution (pricing.resolve_price) and basket quotes.
package pricing

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/pricing/controller"
	"golang-template-v3.2/internal/modules/pricing/repository"
	"golang-template-v3.2/internal/modules/pricing/service"
)

type Module struct {
	Service *service.Service
	ctl     *controller.Controller
}

// New takes the catalog dependency as pricing's own interface.
func New(deps modules.Deps, variants service.VariantFinder) *Module {
	svc := service.New(deps.DB, repository.New(), variants)
	return &Module{Service: svc, ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "pricing" }
