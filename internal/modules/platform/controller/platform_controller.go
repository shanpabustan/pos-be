package controller

import (
	"golang-template-v3.2/internal/modules/platform/model"
	"golang-template-v3.2/internal/modules/platform/service"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"
	"golang-template-v3.2/internal/shared/validator"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

func (h *Controller) Tenant(c fiber.Ctx) error {
	out, err := h.svc.Tenant(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Features(c fiber.Ctx) error {
	out, err := h.svc.Features(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Settings(c fiber.Ctx) error {
	out, err := h.svc.Settings(c.Context())
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) Setting(c fiber.Ctx) error {
	key, err := settingKey(c)
	if err != nil {
		return err
	}
	out, err := h.svc.Setting(c.Context(), key)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) PutSetting(c fiber.Ctx) error {
	key, err := settingKey(c)
	if err != nil {
		return err
	}
	var in model.PutSettingRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.PutSetting(c.Context(), key, in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (h *Controller) DeleteSetting(c fiber.Ctx) error {
	key, err := settingKey(c)
	if err != nil {
		return err
	}
	if err := h.svc.DeleteSetting(c.Context(), key); err != nil {
		return err
	}
	return response.NoContent(c)
}

func settingKey(c fiber.Ctx) (string, error) {
	k := struct {
		Key string `json:"key" validate:"required,max=120,dotted"`
	}{Key: c.Params("key")}
	if err := validator.Struct(k); err != nil {
		return "", apperror.BadRequest("setting key must look like 'module.name' (lowercase, digits, underscores)")
	}
	return k.Key, nil
}
