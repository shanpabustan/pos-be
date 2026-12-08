// Package catalog: products, variants (SKUs), barcodes, UoMs, categories,
// the POS barcode scan and the change_seq sync feed for offline terminals.
package catalog

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/catalog/controller"
	"golang-template-v3.2/internal/modules/catalog/repository"
	"golang-template-v3.2/internal/modules/catalog/service"
)

type Module struct {
	// Service is exported so other modules can depend on it through their
	// own interfaces (pricing.VariantFinder, later sales.ItemResolver).
	Service *service.Service
	// Sites: site products (per-site assortment), availability feed, tax categories.
	Sites *service.Sites
	ctl   *controller.Controller
}

func New(deps modules.Deps) *Module {
	svc := service.New(deps.DB, repository.New())
	return &Module{Service: svc, Sites: service.NewSites(deps.DB), ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "catalog" }
