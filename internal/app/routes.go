// Package app plugs the POS/MMS modules into the template's Fiber app.
// The template keeps ownership of main.go (env loading, DB connect, CORS,
// logger, recover, TLS/listen) and routers/app_route.go; it calls MustMount
// once, after its own routes.
package app

import (
	"context"
	"log"
	"log/slog"
	"os"
	"time"

	"golang-template-v3.2/internal/config"
	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/modules"
	"golang-template-v3.2/internal/modules/audit"
	"golang-template-v3.2/internal/modules/auth"
	"golang-template-v3.2/internal/modules/catalog"
	"golang-template-v3.2/internal/modules/crm"
	"golang-template-v3.2/internal/modules/devices"
	"golang-template-v3.2/internal/modules/fnb"
	"golang-template-v3.2/internal/modules/iam"
	"golang-template-v3.2/internal/modules/integration"
	"golang-template-v3.2/internal/modules/inventory"
	"golang-template-v3.2/internal/modules/loyalty"
	"golang-template-v3.2/internal/modules/org"
	"golang-template-v3.2/internal/modules/platform"
	"golang-template-v3.2/internal/modules/platformadmin"
	"golang-template-v3.2/internal/modules/pricing"
	"golang-template-v3.2/internal/modules/purchasing"
	"golang-template-v3.2/internal/modules/reporting"
	"golang-template-v3.2/internal/modules/sales"
	"golang-template-v3.2/internal/modules/storedvalue"
	"golang-template-v3.2/internal/modules/utility"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/cache"
	"golang-template-v3.2/internal/shared/reqctx"
	"golang-template-v3.2/internal/shared/response"
	"golang-template-v3.2/internal/shared/security"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

// MustMount builds the module dependencies on top of the template's DB
// connections (config.DBConnList) and registers every module under api
// (the template's /api/v1 group). It stops the process on misconfiguration,
// like the template does.
func MustMount(api fiber.Router) {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("POS/MMS module config: ", err)
	}
	logger := newLogger(cfg)

	db, err := database.FromTemplate(cfg, logger)
	if err != nil {
		log.Fatal("POS/MMS module database: ", err)
	}

	deps := modules.Deps{
		Config:      cfg,
		Log:         logger,
		DB:          db,
		Tokens:      security.NewTokenManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTokenTTL, cfg.RefreshTokenTTL),
		Memberships: cache.NewTTL[string, *reqctx.RequestContext](cfg.MembershipCacheTTL),
	}
	mountRoutes(api, deps)
}

// mountRoutes is the one place that lists every module. To add a module,
// create internal/modules/<name> and add one line to the slice below.
func mountRoutes(api fiber.Router, deps modules.Deps) {
	// Prefix middleware for everything registered from here on under /api/v1.
	// The template's own routes were registered earlier and are unaffected.
	api.Use(renderErrors(deps.Log)) // JSON envelope for module errors (main.go sets no ErrorHandler)
	api.Use(requestid.New())
	api.Use(middleware.RequestContext(deps.Config.RequestTimeout))
	if deps.Config.RateLimitPerMin > 0 {
		api.Use(limiter.New(limiter.Config{
			Max:        deps.Config.RateLimitPerMin,
			Expiration: time.Minute,
			LimitReached: func(fiber.Ctx) error {
				return apperror.New(fiber.StatusTooManyRequests, apperror.CodeRateLimited, "rate limit exceeded")
			},
		}))
	}

	api.Get("/health/ready", func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), 2*time.Second)
		defer cancel()
		if err := deps.DB.Ping(ctx); err != nil {
			return response.Message(c, fiber.StatusServiceUnavailable, "database unavailable")
		}
		return response.Message(c, fiber.StatusOK, "ready")
	})

	authModule := auth.New(deps)
	catalogModule := catalog.New(deps)
	integrationModule := integration.New(deps)
	devicesModule := devices.New(deps)

	authenticate := middleware.Authenticate(deps.Tokens, authModule.Service)
	routers := modules.Routers{
		Public: modules.NewRouter(api),
		User:   modules.NewRouter(api, authenticate),
		// Idempotency-Key support on every tenant route (no-op without the header)
		Tenant: modules.NewRouter(api, authenticate, middleware.RequireTenant(),
			middleware.Idempotency(integrationModule.Service.IdempotencyStore())),
	}

	all := []modules.Module{
		authModule,
		platform.New(deps),
		org.New(deps),
		iam.New(deps),
		catalogModule,
		pricing.New(deps, catalogModule.Service), // pricing uses catalog through an interface
		inventory.New(deps),
		crm.New(deps),
		sales.New(deps),
		purchasing.New(deps),
		loyalty.New(deps),
		storedvalue.New(deps),
		integrationModule,
		audit.New(deps),
		reporting.New(deps),
		fnb.New(deps),
		devicesModule, // POS pairing, device boot, on-device sign-in (password / PIN)
		platformadmin.New(deps, devicesModule.Service), // /platform: super admin console
	}
	if deps.Config.EnableUtilityRoutes {
		all = append(all, utility.New(deps))
	}
	for _, m := range all {
		m.RegisterRoutes(routers)
		deps.Log.Debug("module mounted", "module", m.Name())
	}
}

// renderErrors turns errors returned by module handlers into the JSON
// envelope. It plays the role of fiber.Config.ErrorHandler without touching
// the template's fiber.New call in main.go.
func renderErrors(log *slog.Logger) fiber.Handler {
	handle := errorHandler(log)
	return func(c fiber.Ctx) error {
		if err := c.Next(); err != nil {
			return handle(c, err)
		}
		return nil
	}
}

func newLogger(cfg *config.Config) *slog.Logger {
	level := slog.LevelInfo
	if !cfg.IsProduction() {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})).With("env", cfg.Environment)
}
