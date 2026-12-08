// Package middleware contains cross-cutting HTTP concerns only. Business
// rules live in modules; middleware depends on small interfaces (Resolver)
// that modules implement, never on module packages directly.
package middleware

import (
	"context"
	"time"

	"golang-template-v3.2/internal/shared/reqctx"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/google/uuid"
)

// RequestContext creates the per-request reqctx (filled in later by
// Authenticate) and bounds the whole request with a timeout. The timeout
// cancels in-flight SQL through GORM's WithContext.
func RequestContext(timeout time.Duration) fiber.Handler {
	return func(c fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.Context(), timeout)
		defer cancel()
		rc := &reqctx.RequestContext{RequestID: requestid.FromContext(c), ClientIP: c.IP()}
		if t, err := uuid.Parse(c.Get("X-Terminal-ID")); err == nil {
			rc.TerminalID = &t
		}
		c.SetContext(reqctx.With(ctx, rc))
		return c.Next()
	}
}

// RC returns the request context of c (never nil inside the API).
func RC(c fiber.Ctx) *reqctx.RequestContext {
	if rc := reqctx.From(c.Context()); rc != nil {
		return rc
	}
	return &reqctx.RequestContext{}
}
