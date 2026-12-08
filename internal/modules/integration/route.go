package integration

import (
	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	g := r.Tenant.Group("/integration", mw.RequirePermission("integration.manage"))

	g.Get("/webhooks", httpx.Get(s.Webhooks))
	g.Get("/webhooks/:id", httpx.ID("id", s.Webhook))
	g.Post("/webhooks", httpx.Body(s.CreateWebhook, created))
	g.Patch("/webhooks/:id", httpx.IDBody("id", s.UpdateWebhook, ok))
	g.Post("/webhooks/:id/rotate-secret", httpx.IDBody("id", s.RotateSecret, ok))
	g.Delete("/webhooks/:id", httpx.IDBody("id", s.DeleteWebhook, ok))
	g.Get("/webhooks/:id/deliveries", m.deliveries)

	g.Get("/external-refs", httpx.Page(s.FindRefs))
	g.Put("/external-refs", httpx.Body(s.PutRef, ok))
	g.Delete("/external-refs/:id", httpx.IDBody("id", s.DeleteRef, ok))

	g.Post("/imports", m.upload) // multipart: type=products|prices|opening_stock|customers, file=<csv>
	g.Get("/imports", httpx.Page(s.Jobs))
	g.Get("/imports/:id", httpx.ID("id", s.Job))
}

func (m *Module) deliveries(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	return httpx.Page(m.Service.Deliveries(id))(c)
}

func (m *Module) upload(c fiber.Ctx) error {
	jobType := c.FormValue("type")
	fh, err := c.FormFile("file")
	if err != nil {
		return apperror.BadRequest("multipart field 'file' (CSV) is required")
	}
	f, err := fh.Open()
	if err != nil {
		return apperror.BadRequest("cannot read the uploaded file").Wrap(err)
	}
	defer f.Close()
	job, err := m.Service.Import(c.Context(), jobType, fh.Filename, f)
	if err != nil {
		return err
	}
	return response.Created(c, job)
}
