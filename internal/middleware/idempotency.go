package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"golang-template-v3.2/internal/shared/apperror"

	"github.com/gofiber/fiber/v3"
)

const IdempotencyHeader = "Idempotency-Key"

// StoredResponse is a previously completed response for a key.
type StoredResponse struct {
	Status int
	Body   []byte
}

// IdempotencyStore persists keys per tenant (integration.idempotency_keys).
type IdempotencyStore interface {
	// Begin claims the key. It returns a stored response to replay, or nil
	// when the caller should execute the request. It fails with 422 when the
	// key was used for a different request and 409 while one is in flight.
	Begin(ctx context.Context, key, requestHash, method, path string) (*StoredResponse, error)
	Complete(ctx context.Context, key string, status int, body []byte) error
	Release(ctx context.Context, key string) error
}

// Idempotency makes mutating requests with an Idempotency-Key safe to retry:
// the first response (status < 500) is stored for 24h and replayed for the
// same key + same request. Errors and 5xx release the key so a retry runs again.
func Idempotency(store IdempotencyStore) fiber.Handler {
	return func(c fiber.Ctx) error {
		key := strings.TrimSpace(c.Get(IdempotencyHeader))
		switch c.Method() {
		case fiber.MethodPost, fiber.MethodPut, fiber.MethodPatch, fiber.MethodDelete:
		default:
			return c.Next()
		}
		if key == "" {
			return c.Next()
		}
		if len(key) < 8 || len(key) > 200 {
			return apperror.BadRequest("Idempotency-Key must be 8-200 characters")
		}
		sum := sha256.Sum256(append([]byte(c.Method()+" "+c.Path()+"\n"), c.Body()...))
		hash := hex.EncodeToString(sum[:])

		replay, err := store.Begin(c.Context(), key, hash, c.Method(), c.Path())
		if err != nil {
			return err
		}
		if replay != nil {
			c.Set("Idempotent-Replayed", "true")
			c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
			return c.Status(replay.Status).Send(replay.Body)
		}

		if err := c.Next(); err != nil {
			_ = store.Release(c.Context(), key)
			return err
		}
		status := c.Response().StatusCode()
		if status >= 500 {
			_ = store.Release(c.Context(), key)
			return nil
		}
		body := append([]byte(nil), c.Response().Body()...)
		return store.Complete(c.Context(), key, status, body)
	}
}
