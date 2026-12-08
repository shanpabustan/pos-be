// Package response writes the one JSON envelope every endpoint returns.
// It keeps the field names of the original template (ret_code, message,
// response, error) so existing clients keep working, and adds request_id and
// meta (pagination).
package response

import (
	"net/http"
	"strconv"
	"time"

	"golang-template-v3.2/internal/shared/apperror"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

type Envelope struct {
	ResponseTime time.Time  `json:"response_time"`
	RequestID    string     `json:"request_id,omitempty"`
	RetCode      string     `json:"ret_code"`
	Message      string     `json:"message"`
	Data         any        `json:"response,omitempty"`
	Meta         any        `json:"meta,omitempty"`
	Error        *ErrorBody `json:"error,omitempty"`
}

type ErrorBody struct {
	Code   apperror.Code         `json:"code"`
	Fields []apperror.FieldError `json:"fields,omitempty"`
}

func write(c fiber.Ctx, status int, msg string, data, meta any, eb *ErrorBody) error {
	return c.Status(status).JSON(Envelope{
		ResponseTime: time.Now().UTC(),
		RequestID:    requestid.FromContext(c),
		RetCode:      strconv.Itoa(status),
		Message:      msg,
		Data:         data,
		Meta:         meta,
		Error:        eb,
	})
}

func OK(c fiber.Ctx, data any) error { return write(c, http.StatusOK, "success", data, nil, nil) }

func Created(c fiber.Ctx, data any) error {
	return write(c, http.StatusCreated, "created", data, nil, nil)
}

func Message(c fiber.Ctx, status int, msg string) error { return write(c, status, msg, nil, nil, nil) }

func NoContent(c fiber.Ctx) error { return c.SendStatus(http.StatusNoContent) }

// List writes a page of items plus its pagination meta.
func List(c fiber.Ctx, items any, meta any) error {
	return write(c, http.StatusOK, "success", items, meta, nil)
}

// Error writes an *apperror.Error. Only the safe Message, Code and Fields are
// sent; the internal cause is logged by the error handler.
func Error(c fiber.Ctx, e *apperror.Error) error {
	return write(c, e.Status, e.Message, nil, nil, &ErrorBody{Code: e.Code, Fields: e.Fields})
}
