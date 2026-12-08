// Package httpx holds the small helpers every controller uses: bind and
// validate a body, read typed path/query params. Controllers stay thin:
// parse -> call service -> write response.
package httpx

import (
	"strings"

	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/validator"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// BindJSON decodes the JSON body into dst and validates its `validate` tags.
func BindJSON(c fiber.Ctx, dst any) error {
	if len(c.Body()) == 0 {
		return apperror.BadRequest("request body is required")
	}
	if err := c.Bind().JSON(dst); err != nil {
		return apperror.BadRequest("malformed JSON body").Wrap(err)
	}
	return validator.Struct(dst)
}

// BindQuery decodes query parameters (`query:"name"` tags) and validates them.
func BindQuery(c fiber.Ctx, dst any) error {
	if err := c.Bind().Query(dst); err != nil {
		return apperror.BadRequest("invalid query parameters").Wrap(err)
	}
	return validator.Struct(dst)
}

// UUIDParam reads a required UUID path parameter.
func UUIDParam(c fiber.Ctx, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params(name))
	if err != nil {
		return uuid.Nil, apperror.BadRequest("path parameter '" + name + "' must be a UUID")
	}
	return id, nil
}

// OptionalUUIDQuery reads an optional UUID query parameter.
func OptionalUUIDQuery(c fiber.Ctx, name string) (*uuid.UUID, error) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, apperror.BadRequest("query parameter '" + name + "' must be a UUID")
	}
	return &id, nil
}
