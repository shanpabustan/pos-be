// Package controller maps HTTP to the auth service. No business logic here.
package controller

import (
	"golang-template-v3.2/internal/modules/auth/model"
	"golang-template-v3.2/internal/modules/auth/service"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

// Login  POST /auth/login
func (h *Controller) Login(c fiber.Ctx) error {
	var in model.LoginRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Login(c.Context(), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// Refresh  POST /auth/refresh
func (h *Controller) Refresh(c fiber.Ctx) error {
	var in model.RefreshRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.Refresh(c.Context(), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// Me  GET /auth/me
func (h *Controller) Me(c fiber.Ctx) error {
	out, err := h.svc.Me(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// Tenants  GET /auth/tenants
func (h *Controller) Tenants(c fiber.Ctx) error {
	out, err := h.svc.Tenants(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// SwitchTenant  POST /auth/switch-tenant
func (h *Controller) SwitchTenant(c fiber.Ctx) error {
	var in model.SwitchTenantRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.SwitchTenant(c.Context(), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
