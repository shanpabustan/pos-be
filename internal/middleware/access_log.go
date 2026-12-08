package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
)

// AccessLog writes one structured line per request. It runs the error
// handler itself so the logged status is the one the client receives.
func AccessLog(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		if err := c.Next(); err != nil {
			if herr := c.App().ErrorHandler(c, err); herr != nil {
				_ = c.SendStatus(fiber.StatusInternalServerError)
			}
		}
		rc := RC(c)
		status := c.Response().StatusCode()
		attrs := []any{
			"request_id", rc.RequestID,
			"method", c.Method(),
			"route", c.FullPath(),
			"path", c.Path(),
			"status", status,
			"latency_ms", time.Since(start).Milliseconds(),
			"ip", c.IP(),
		}
		if rc.HasTenant() {
			attrs = append(attrs, "tenant_id", rc.TenantID.String())
		}
		if rc.UserIDString() != "" {
			attrs = append(attrs, "user_id", rc.UserIDString())
		}
		switch {
		case status >= 500:
			log.Error("http", attrs...)
		case status >= 400:
			log.Warn("http", attrs...)
		default:
			log.Info("http", attrs...)
		}
		return nil
	}
}
