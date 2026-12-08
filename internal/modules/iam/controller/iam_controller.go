package controller

import (
	"golang-template-v3.2/internal/modules/iam/model"
	"golang-template-v3.2/internal/modules/iam/service"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

func (h *Controller) Permissions(c fiber.Ctx) error {
	out, err := h.svc.Permissions(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Roles(c fiber.Ctx) error {
	out, err := h.svc.Roles(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Role(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.Role(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) CreateRole(c fiber.Ctx) error {
	var in model.CreateRoleRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.CreateRole(c.Context(), in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) UpdateRole(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.UpdateRoleRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.UpdateRole(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) SetRolePermissions(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.SetRolePermissionsRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SetRolePermissions(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Memberships(c fiber.Ctx) error {
	var f model.MembershipFilter
	if err := httpx.BindQuery(c, &f); err != nil {
		return err
	}
	items, meta, err := h.svc.Memberships(c.Context(), f, pagination.FromQuery(c))
	if err != nil {
		return err
	}
	return response.List(c, items, meta)
}

func (h *Controller) Membership(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.Membership(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) UpdateMembership(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.UpdateMembershipRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.UpdateMembership(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Assignments(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := h.svc.Assignments(c.Context(), id)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) AssignRole(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.AssignRoleRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.AssignRole(c.Context(), id, in)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (h *Controller) RevokeRole(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	aid, err := httpx.UUIDParam(c, "assignmentId")
	if err != nil {
		return err
	}
	if err := h.svc.RevokeRole(c.Context(), id, aid); err != nil {
		return err
	}
	return response.NoContent(c)
}
