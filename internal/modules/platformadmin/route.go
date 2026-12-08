package platformadmin

import (
	"time"

	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/platformadmin/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// RegisterRoutes mounts /api/v1/platform. These routes take platform tokens
// only (POST /platform/auth/login); tenant tokens are rejected here and
// platform tokens are rejected on every tenant route.
//
// Roles: super_admin can do everything; support can read, provision, open
// support sessions and pair devices; billing can read and manage plans and
// subscriptions.
func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated
	const support, billing = mw.PlatformSupport, mw.PlatformBilling

	strict := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(fiber.Ctx) error {
			return apperror.New(fiber.StatusTooManyRequests, apperror.CodeRateLimited, "too many attempts; try again later")
		},
	})
	pub := r.Public.Group("/platform/auth")
	pub.Post("/login", strict, httpx.Body(s.Login, ok))
	pub.Post("/refresh", strict, httpx.Body(s.Refresh, ok))

	g := r.Public.Group("/platform", mw.AuthenticatePlatform(m.deps.Tokens, s))
	g.Get("/auth/me", httpx.Get(s.Me))
	g.Get("/overview", httpx.Get(s.Overview))

	// tenants
	g.Get("/tenants", httpx.Page(s.Tenants))
	g.Get("/tenants/:id", httpx.ID("id", s.Tenant))
	g.Post("/tenants", mw.RequirePlatformRole(support), httpx.Body(s.Provision, created))
	g.Patch("/tenants/:id", mw.RequirePlatformRole(support, billing), httpx.IDBody("id", s.UpdateTenant, ok))
	g.Put("/tenants/:id/features", mw.RequirePlatformRole(support, billing), httpx.IDBody("id", s.SetFeatures, ok))
	g.Put("/tenants/:id/subscription", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.SetSubscription, ok))

	// support sessions ("act as tenant" through the Back Office API)
	g.Post("/tenants/:id/support-sessions", mw.RequirePlatformRole(support), httpx.IDBody("id", s.OpenSupport, created))
	g.Get("/support-sessions", httpx.Page(s.SupportSessions))
	g.Post("/support-sessions/:id/end", mw.RequirePlatformRole(support), httpx.IDBody("id", s.EndSupport, ok))

	// terminals and POS devices
	g.Get("/tenants/:id/terminals", httpx.ID("id", s.Terminals))
	g.Post("/tenants/:id/terminals/:terminalId/pairing-code", mw.RequirePlatformRole(support), m.pairingCode)
	g.Post("/tenants/:id/devices/:deviceId/revoke", mw.RequirePlatformRole(support), m.revokeDevice)

	// subscription control (manual billing)
	g.Get("/subscriptions", httpx.Page(s.Subscriptions))
	g.Get("/tenants/:id/subscription", httpx.ID("id", s.Subscription))
	g.Post("/tenants/:id/subscription/extend", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.ExtendSubscription, ok))
	g.Post("/tenants/:id/subscription/cancel", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.CancelSubscription, ok))
	g.Post("/tenants/:id/subscription/reactivate", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.ReactivateSubscription, ok))
	g.Put("/tenants/:id/subscription/limits", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.SetLimits, ok))
	g.Get("/tenants/:id/payments", m.payments)
	g.Post("/tenants/:id/payments", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.RecordPayment, created))
	g.Get("/tenants/:id/usage", httpx.ID("id", s.Usage))

	// tenant settings (typed for known keys; GET /platform/settings/catalog)
	g.Get("/settings/catalog", httpx.Get(s.SettingsCatalogList))
	g.Get("/tenants/:id/settings", httpx.ID("id", s.Settings))
	g.Put("/tenants/:id/settings/:key", mw.RequirePlatformRole(support), m.putSetting)
	g.Delete("/tenants/:id/settings/:key", mw.RequirePlatformRole(support), m.deleteSetting)

	// plans
	g.Get("/plans", httpx.Get(s.Plans))
	g.Post("/plans", mw.RequirePlatformRole(billing), httpx.Body(s.CreatePlan, created))
	g.Patch("/plans/:id", mw.RequirePlatformRole(billing), httpx.IDBody("id", s.UpdatePlan, ok))

	// console admins (super_admin only) and audit
	g.Get("/admins", mw.RequirePlatformRole(), httpx.Get(s.Admins))
	g.Post("/admins", mw.RequirePlatformRole(), httpx.Body(s.CreateAdmin, created))
	g.Patch("/admins/:id", mw.RequirePlatformRole(), httpx.IDBody("id", s.UpdateAdmin, ok))
	g.Get("/audit", httpx.Page(s.Audit))
}

func (m *Module) pairingCode(c fiber.Ctx) error {
	tenantID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	terminalID, err := httpx.UUIDParam(c, "terminalId")
	if err != nil {
		return err
	}
	out, err := m.Service.PairingCode(c.Context(), tenantID, terminalID)
	if err != nil {
		return err
	}
	return response.Created(c, out)
}

func (m *Module) revokeDevice(c fiber.Ctx) error {
	tenantID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	deviceID, err := httpx.UUIDParam(c, "deviceId")
	if err != nil {
		return err
	}
	out, err := m.Service.RevokeDevice(c.Context(), tenantID, deviceID)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (m *Module) payments(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	return httpx.Page(m.Service.PaymentsFor(id))(c)
}

func (m *Module) putSetting(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	var in model.PutSettingRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := m.Service.PutSetting(c.Context(), id, c.Params("key"), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (m *Module) deleteSetting(c fiber.Ctx) error {
	id, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return err
	}
	out, err := m.Service.DeleteSetting(c.Context(), id, c.Params("key"))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
