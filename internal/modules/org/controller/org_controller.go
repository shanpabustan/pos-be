package controller

import (
	"golang-template-v3.2/internal/modules/org/model"
	"golang-template-v3.2/internal/modules/org/service"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

func optStr(c fiber.Ctx, name string) *string {
	if v := c.Query(name); v != "" {
		return &v
	}
	return nil
}

// ------------------------------------------------------------- org units --

// ListOrgUnits  GET /org/units?status=&root_id=
func (h *Controller) ListOrgUnits(c fiber.Ctx) error {
	root, err := httpx.OptionalUUIDQuery(c, "root_id")
	if err != nil {
		return err
	}
	out, err := h.svc.ListOrgUnits(c.Context(), optStr(c, "status"), root)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) GetOrgUnit(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.GetOrgUnit(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateOrgUnit(c fiber.Ctx) error {
	var in model.CreateOrgUnitRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateOrgUnit(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) UpdateOrgUnit(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.UpdateOrgUnitRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.UpdateOrgUnit(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) MoveOrgUnit(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.MoveOrgUnitRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.MoveOrgUnit(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// --------------------------------------------------------- legal entities --

func (h *Controller) ListLegalEntities(c fiber.Ctx) error {
	out, err := h.svc.ListLegalEntities(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateLegalEntity(c fiber.Ctx) error {
	var in model.CreateLegalEntityRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateLegalEntity(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

// -------------------------------------------------------------- locations --

// ListLocations  GET /org/locations?status=&location_type=&q=&page=&limit=
func (h *Controller) ListLocations(c fiber.Ctx) error {
	var f model.LocationFilter
	if err := httpx.BindQuery(c, &f); err != nil {
		return err
	}
	items, meta, err := h.svc.ListLocations(c.Context(), f, pagination.FromQuery(c))
	if err != nil {
		return err
	}
	return response.List(c, items, meta)
}

func (h *Controller) GetLocation(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.GetLocation(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateLocation(c fiber.Ctx) error {
	var in model.CreateLocationRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateLocation(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) UpdateLocation(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.UpdateLocationRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.UpdateLocation(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// -------------------------------------------------------------- terminals --

func (h *Controller) ListTerminals(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.ListTerminals(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateTerminal(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.CreateTerminalRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateTerminal(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) UpdateTerminal(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.UpdateTerminalRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.UpdateTerminal(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) ListBlocks(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.ListBlocks(c.Context(), id, optStr(c, "status"))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// ----------------------------------------------------- document numbering --

func (h *Controller) ListSequences(c fiber.Ctx) error {
	out, err := h.svc.ListSequences(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateSequence(c fiber.Ctx) error {
	var in model.CreateSequenceRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateSequence(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) ReserveBlock(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.ReserveBlockRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.ReserveBlock(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}
