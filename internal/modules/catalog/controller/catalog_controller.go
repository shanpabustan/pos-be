package controller

import (
	"strings"

	"golang-template-v3.2/internal/modules/catalog/model"
	"golang-template-v3.2/internal/modules/catalog/service"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

// ListProducts  GET /catalog/products?q=&status=&category_id=&brand_id=&visible_at=&page=&limit=
func (h *Controller) ListProducts(c fiber.Ctx) error {
	var f model.ProductFilter
	if err := httpx.BindQuery(c, &f); err != nil {
		return err
	}
	visibleAt, err := httpx.OptionalUUIDQuery(c, "visible_at")
	if err != nil {
		return err
	}
	items, meta, err := h.svc.ListProducts(c.Context(), f, visibleAt, pagination.FromQuery(c))
	if err != nil {
		return err
	}
	return response.List(c, items, meta)
}

func (h *Controller) GetProduct(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.GetProduct(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateProduct(c fiber.Ctx) error {
	var in model.CreateProductRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateProduct(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) UpdateProduct(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.UpdateProductRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.UpdateProduct(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) AddVariant(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.CreateVariantRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.AddVariant(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) Uoms(c fiber.Ctx) error {
	out, err := h.svc.Uoms(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Categories(c fiber.Ctx) error {
	out, err := h.svc.Categories(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// Scan  GET /catalog/scan/:barcode?location_id=
func (h *Controller) Scan(c fiber.Ctx) error {
	loc, err := httpx.OptionalUUIDQuery(c, "location_id")
	if err != nil {
		return err
	}
	if loc == nil {
		return apperror.BadRequest("location_id is required")
	}
	out, err := h.svc.Scan(c.Context(), *loc, strings.TrimSpace(c.Params("barcode")))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// Changes  GET /catalog/changes/:entity?since=&limit=   entity = products|variants|barcodes
func (h *Controller) Changes(c fiber.Ctx) error {
	since := fiber.Query[int64](c, "since", 0)
	limit := fiber.Query[int](c, "limit", 500)
	var (
		out any
		err error
	)
	switch c.Params("entity") {
	case "products":
		out, err = h.svc.ProductChanges(c.Context(), since, limit)
	case "variants":
		out, err = h.svc.VariantChanges(c.Context(), since, limit)
	case "barcodes":
		out, err = h.svc.BarcodeChanges(c.Context(), since, limit)
	default:
		return apperror.NotFound("change feed")
	}
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
