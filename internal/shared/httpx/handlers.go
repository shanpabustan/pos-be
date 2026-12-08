package httpx

import (
	"context"

	"golang-template-v3.2/internal/shared/pagination"
	"golang-template-v3.2/internal/shared/response"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

// Generic handler adapters. A controller method that would only "bind ->
// call service -> respond" can be written as one line:
//
//	Post:  httpx.Body(h.svc.CreateTransfer, fiber.StatusCreated)
//	Get:   httpx.ID("id", h.svc.GetTransfer)
//	Post:  httpx.IDBody("id", h.svc.ShipTransfer, fiber.StatusOK)
//	List:  httpx.Page(h.svc.ListMovements)
//
// Service signatures stay plain Go (ctx first), so services remain testable
// without Fiber.

func respond(c fiber.Ctx, status int, out any) error {
	if status == fiber.StatusCreated {
		return response.Created(c, out)
	}
	return response.OK(c, out)
}

// Get calls a service method that needs no input.
func Get[Out any](fn func(context.Context) (Out, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		out, err := fn(c.Context())
		if err != nil {
			return err
		}
		return response.OK(c, out)
	}
}

// Body binds and validates a JSON body.
func Body[In any, Out any](fn func(context.Context, In) (Out, error), status int) fiber.Handler {
	return func(c fiber.Ctx) error {
		var in In
		if err := BindJSON(c, &in); err != nil {
			return err
		}
		out, err := fn(c.Context(), in)
		if err != nil {
			return err
		}
		return respond(c, status, out)
	}
}

// ID reads a UUID path parameter.
func ID[Out any](param string, fn func(context.Context, uuid.UUID) (Out, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := UUIDParam(c, param)
		if err != nil {
			return err
		}
		out, err := fn(c.Context(), id)
		if err != nil {
			return err
		}
		return response.OK(c, out)
	}
}

// IDBody reads a UUID path parameter and a JSON body.
func IDBody[In any, Out any](param string, fn func(context.Context, uuid.UUID, In) (Out, error), status int) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, err := UUIDParam(c, param)
		if err != nil {
			return err
		}
		var in In
		if len(c.Body()) > 0 {
			if err := BindJSON(c, &in); err != nil {
				return err
			}
		}
		out, err := fn(c.Context(), id, in)
		if err != nil {
			return err
		}
		return respond(c, status, out)
	}
}

// Query binds and validates query parameters.
func Query[Q any, Out any](fn func(context.Context, Q) (Out, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		var q Q
		if err := BindQuery(c, &q); err != nil {
			return err
		}
		out, err := fn(c.Context(), q)
		if err != nil {
			return err
		}
		return response.OK(c, out)
	}
}

// Page binds a filter from the query string plus ?page=&limit=.
func Page[Q any, T any](fn func(context.Context, Q, pagination.Params) ([]T, pagination.Meta, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		var q Q
		if err := BindQuery(c, &q); err != nil {
			return err
		}
		items, meta, err := fn(c.Context(), q, pagination.FromQuery(c))
		if err != nil {
			return err
		}
		return response.List(c, items, meta)
	}
}
