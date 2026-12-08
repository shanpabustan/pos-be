package controller

import (
	"golang-template-v3.2/internal/modules/pricing/model"
	"golang-template-v3.2/internal/modules/pricing/service"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

func (h *Controller) ListPriceLists(c fiber.Ctx) error {
	var status *string
	if v := c.Query("status"); v != "" {
		status = &v
	}
	out, err := h.svc.ListPriceLists(c.Context(), status)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) GetPriceList(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.GetPriceList(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreatePriceList(c fiber.Ctx) error {
	var in model.CreatePriceListRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreatePriceList(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) ListAssignments(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.ListAssignments(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Assign(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.CreateAssignmentRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Assign(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

// ListItems  GET /pricing/price-lists/:id/items?variant_id=&current=true&page=&limit=
func (h *Controller) ListItems(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	variant, err := httpx.OptionalUUIDQuery(c, "variant_id")
	if err != nil {
		return err
	}
	items, meta, err := h.svc.ListItems(c.Context(), id, variant, fiber.Query[bool](c, "current", false), pagination.FromQuery(c))
	if err != nil {
		return err
	}
	return response.List(c, items, meta)
}

func (h *Controller) SetPrice(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.SetPriceRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SetPrice(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

// Resolve  GET /pricing/resolve?location_id=&variant_id=&uom_id=&qty=&channel=&currency=&at=
func (h *Controller) Resolve(c fiber.Ctx) error {
	var q model.ResolveQuery
	if err := httpx.BindQuery(c, &q); err != nil {
		return err
	}
	out, err := h.svc.Resolve(c.Context(), q)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// Quote  POST /pricing/quote
func (h *Controller) Quote(c fiber.Ctx) error {
	var in model.QuoteRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Quote(c.Context(), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
