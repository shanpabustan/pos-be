// Package controller: inventory HTTP bindings. Each handler only binds input
// and calls one service method (via the httpx adapters).
package controller

import (
	"golang-template-v3.2/internal/modules/inventory/service"
	"golang-template-v3.2/internal/shared/httpx"

	"github.com/gofiber/fiber/v3"
)

type Controller struct {
	Balances, Movements fiber.Handler

	ReasonCodes, CreateReasonCode           fiber.Handler
	Lots, CreateLot, SetLotStatus           fiber.Handler
	Serials, RegisterSerials                fiber.Handler
	Adjustments, Adjustment                 fiber.Handler
	CreateAdjustment, PostAdjustment        fiber.Handler
	ReverseAdjustment                       fiber.Handler
	Transfers, Transfer, CreateTransfer     fiber.Handler
	ShipTransfer, ReceiveTransfer           fiber.Handler
	CancelTransfer                          fiber.Handler
	Counts, Count, CreateCount, EnterCounts fiber.Handler
	StartCount, SubmitCount, PostCount      fiber.Handler
	CancelCount                             fiber.Handler
	Reservations, Reserve, Release          fiber.Handler
	Rules, UpsertRule, ReplenishmentStatus  fiber.Handler
	ExpiringLots                            fiber.Handler
}

func New(s *service.Service) *Controller {
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	return &Controller{
		Balances:  httpx.Page(s.Balances),
		Movements: httpx.Page(s.Movements),

		ReasonCodes:      httpx.Get(s.ReasonCodes),
		CreateReasonCode: httpx.Body(s.CreateReasonCode, created),
		Lots:             httpx.Query(s.Lots),
		CreateLot:        httpx.Body(s.CreateLot, created),
		SetLotStatus:     httpx.IDBody("id", s.SetLotStatus, ok),
		Serials:          httpx.Page(s.Serials),
		RegisterSerials:  httpx.Body(s.RegisterSerials, created),

		Adjustments:       httpx.Page(s.Adjustments),
		Adjustment:        httpx.ID("id", s.Adjustment),
		CreateAdjustment:  httpx.Body(s.CreateAdjustment, created),
		PostAdjustment:    httpx.IDBody("id", s.PostAdjustment, ok),
		ReverseAdjustment: httpx.IDBody("id", s.ReverseAdjustment, ok),

		Transfers:       httpx.Page(s.Transfers),
		Transfer:        httpx.ID("id", s.Transfer),
		CreateTransfer:  httpx.Body(s.CreateTransfer, created),
		ShipTransfer:    httpx.IDBody("id", s.ShipTransfer, ok),
		ReceiveTransfer: httpx.IDBody("id", s.ReceiveTransfer, ok),
		CancelTransfer:  httpx.IDBody("id", s.CancelTransfer, ok),

		Counts:      httpx.Page(s.Counts),
		Count:       httpx.ID("id", s.Count),
		CreateCount: httpx.Body(s.CreateCount, created),
		EnterCounts: httpx.IDBody("id", s.EnterCounts, ok),
		StartCount:  httpx.IDBody("id", s.StartCount, ok),
		SubmitCount: httpx.IDBody("id", s.SubmitCount, ok),
		PostCount:   httpx.IDBody("id", s.PostCount, ok),
		CancelCount: httpx.IDBody("id", s.CancelCount, ok),

		Reservations: httpx.Page(s.Reservations),
		Reserve:      httpx.Body(s.Reserve, created),
		Release:      httpx.IDBody("id", s.Release, ok),

		Rules:               httpx.Page(s.Rules),
		UpsertRule:          httpx.Body(s.UpsertRule, ok),
		ReplenishmentStatus: httpx.Query(s.ReplenishmentStatus),
		ExpiringLots:        httpx.Page(s.ExpiringLots),
	}
}
