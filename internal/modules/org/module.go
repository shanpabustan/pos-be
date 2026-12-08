// Package org: the org tree (HQ / brands / regions / legal entities /
// locations), terminals, and gapless document numbering.
package org

import (
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/org/controller"
	"golang-template-v3.2/internal/modules/org/repository"
	"golang-template-v3.2/internal/modules/org/service"
)

type Module struct {
	// Service is exported for other modules (e.g. sales uses
	// NextDocumentNumberTx inside its own transaction).
	Service *service.Service
	ctl     *controller.Controller
}

func New(deps modules.Deps) *Module {
	svc := service.New(deps.DB, repository.New())
	return &Module{Service: svc, ctl: controller.New(svc)}
}

func (m *Module) Name() string { return "org" }
