package app

import (
	"errors"
	"log/slog"

	"golang-template-v3.2/internal/database"
	"golang-template-v3.2/internal/middleware"
	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
)

// errorHandler is the single place errors become HTTP responses.
// Order: *apperror.Error -> *fiber.Error -> database.MapError (pg/gorm/ctx).
func errorHandler(log *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		var ae *apperror.Error
		var fe *fiber.Error
		switch {
		case errors.As(err, &ae):
		case errors.As(err, &fe):
			ae = apperror.New(fe.Code, codeForStatus(fe.Code), fe.Message)
		default:
			ae = database.MapError(err)
		}

		if ae.Status >= 500 {
			rc := middleware.RC(c)
			log.Error("request failed",
				"request_id", rc.RequestID, "route", c.FullPath(),
				"code", ae.Code, "error", err.Error())
		}
		return response.Error(c, ae)
	}
}

func codeForStatus(status int) apperror.Code {
	switch status {
	case fiber.StatusBadRequest:
		return apperror.CodeBadRequest
	case fiber.StatusUnauthorized:
		return apperror.CodeUnauthenticated
	case fiber.StatusForbidden:
		return apperror.CodeForbidden
	case fiber.StatusNotFound, fiber.StatusMethodNotAllowed:
		return apperror.CodeNotFound
	case fiber.StatusRequestEntityTooLarge, fiber.StatusUnprocessableEntity:
		return apperror.CodeBadRequest
	case fiber.StatusTooManyRequests:
		return apperror.CodeRateLimited
	case fiber.StatusRequestTimeout, fiber.StatusGatewayTimeout:
		return apperror.CodeTimeout
	}
	if status >= 500 {
		return apperror.CodeInternal
	}
	return apperror.CodeBadRequest
}
