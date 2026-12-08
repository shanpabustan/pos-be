package devices

import (
	"strings"
	"time"

	mw "golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/devices/model"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/httpx"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// DeviceKeyHeader carries the key a device received when it was paired.
const DeviceKeyHeader = "X-Device-Key"

const deviceLocal = "pos.device"

func (m *Module) RegisterRoutes(r modules.Routers) {
	s := m.Service
	const ok, created = fiber.StatusOK, fiber.StatusCreated

	// Tenant side (Back Office / support session).
	org := r.Tenant.Group("/org", mw.RequirePermission("org.manage"))
	org.Post("/terminals/:id/pairing-code", httpx.IDBody("id", s.IssueCode, created))
	org.Get("/terminals/:id/devices", httpx.ID("id", s.Devices))
	org.Post("/devices/:id/revoke", httpx.IDBody("id", s.Revoke, ok))

	iam := r.Tenant.Group("/iam", mw.RequirePermission("iam.manage"))
	iam.Put("/memberships/:id/pin", httpx.IDBody("id", s.SetPIN, ok))
	iam.Delete("/memberships/:id/pin", httpx.IDBody("id", s.ClearPIN, ok))

	// Device side. Pairing and sign-in are brute-force targets: 10/min per IP.
	strict := limiter.New(limiter.Config{
		Max:        10,
		Expiration: time.Minute,
		LimitReached: func(fiber.Ctx) error {
			return apperror.New(fiber.StatusTooManyRequests, apperror.CodeRateLimited, "too many attempts; try again later")
		},
	})
	dev := r.Public.Group("/devices")
	dev.Post("/pair", strict, httpx.Body(s.Pair, created))
	dev.Get("/me", m.requireDevice, m.me)
	dev.Post("/login", strict, m.requireDevice, m.login)
	dev.Get("/roster", m.requireDevice, m.roster)   // offline PIN sign-in
	dev.Post("/sync", m.requireDevice, m.syncSales) // sales rung up offline
}

func (m *Module) roster(c fiber.Ctx) error {
	out, err := m.Service.Roster(c.Context(), device(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (m *Module) syncSales(c fiber.Ctx) error {
	var in model.DeviceSyncRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := m.Service.Sync(c.Context(), device(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

// requireDevice authenticates X-Device-Key and stores the device in Locals.
func (m *Module) requireDevice(c fiber.Ctx) error {
	key := strings.TrimSpace(c.Get(DeviceKeyHeader))
	if key == "" {
		return apperror.Unauthenticated("missing " + DeviceKeyHeader)
	}
	d, err := m.Service.Device(c.Context(), key)
	if err != nil {
		return err
	}
	rc := mw.RC(c)
	tid := d.TerminalID
	rc.TerminalID = &tid
	c.Locals(deviceLocal, d)
	return c.Next()
}

func device(c fiber.Ctx) *model.DeviceKeyRow {
	d, _ := c.Locals(deviceLocal).(*model.DeviceKeyRow)
	return d
}

func (m *Module) me(c fiber.Ctx) error {
	out, err := m.Service.Me(c.Context(), device(c))
	if err != nil {
		return err
	}
	return response.OK(c, out)
}

func (m *Module) login(c fiber.Ctx) error {
	var in model.DeviceLoginRequest
	if err := httpx.BindJSON(c, &in); err != nil {
		return err
	}
	out, err := m.Service.Login(c.Context(), device(c), in)
	if err != nil {
		return err
	}
	return response.OK(c, out)
}
