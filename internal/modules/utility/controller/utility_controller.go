package controller

import (
	"golang-template-v3.2/internal/modules/utility/model"
	"golang-template-v3.2/internal/modules/utility/service"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

type Controller struct{ svc *service.Service }

func New(svc *service.Service) *Controller { return &Controller{svc: svc} }

func (h *Controller) HashPassword(c fiber.Ctx) error {
	var in model.HashPasswordRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := h.svc.HashPassword(in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
