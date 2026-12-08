// Package apperror defines the single error type that crosses layer
// boundaries. Repositories and services return *Error (or plain errors that the
// HTTP error handler maps); controllers never build HTTP responses for errors.
package apperror

import (
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable, machine-readable error code. Clients switch on it, so
// never rename one; add a new code instead.
type Code string

const (
	CodeBadRequest         Code = "BAD_REQUEST"
	CodeValidation         Code = "VALIDATION_FAILED"
	CodeUnauthenticated    Code = "UNAUTHENTICATED"
	CodeForbidden          Code = "FORBIDDEN"
	CodePolicyViolation    Code = "POLICY_VIOLATION" // org.tg_enforce_policy (SQLSTATE 42501)
	CodeNotFound           Code = "NOT_FOUND"
	CodeConflict           Code = "CONFLICT"
	CodeVersionConflict    Code = "VERSION_CONFLICT" // optimistic lock: stale "version"
	CodeDuplicate          Code = "DUPLICATE"
	CodeBusinessRule       Code = "BUSINESS_RULE" // RAISE EXCEPTION in a DB function
	CodeFeatureDisabled    Code = "FEATURE_DISABLED"
	CodeTenantInactive     Code = "TENANT_INACTIVE"
	CodeRateLimited        Code = "RATE_LIMITED"
	CodeTimeout            Code = "TIMEOUT"
	CodeInternal           Code = "INTERNAL"
	CodeServiceUnavailable Code = "SERVICE_UNAVAILABLE"
)

// FieldError is one entry of a validation failure.
type FieldError struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type Error struct {
	Status  int          // HTTP status
	Code    Code         // stable machine code
	Message string       // safe to show to the client
	Fields  []FieldError // validation details (optional)
	Err     error        // internal cause; logged, never sent to the client
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.Err }

// Wrap attaches an internal cause without changing what the client sees.
func (e *Error) Wrap(err error) *Error {
	cp := *e
	cp.Err = err
	return &cp
}

func New(status int, code Code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func BadRequest(msg string) *Error { return New(http.StatusBadRequest, CodeBadRequest, msg) }
func Unauthenticated(msg string) *Error {
	return New(http.StatusUnauthorized, CodeUnauthenticated, msg)
}
func Forbidden(msg string) *Error { return New(http.StatusForbidden, CodeForbidden, msg) }
func NotFound(entity string) *Error {
	return New(http.StatusNotFound, CodeNotFound, entity+" not found")
}
func Conflict(msg string) *Error { return New(http.StatusConflict, CodeConflict, msg) }
func VersionConflict() *Error {
	return New(http.StatusConflict, CodeVersionConflict,
		"the record was changed by someone else; reload it and try again")
}
func BusinessRule(msg string) *Error {
	return New(http.StatusUnprocessableEntity, CodeBusinessRule, msg)
}
func FeatureDisabled(module string) *Error {
	return New(http.StatusForbidden, CodeFeatureDisabled, "module '"+module+"' is not enabled for this tenant")
}
func Internal(err error) *Error {
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal,
		Message: "an unexpected error occurred", Err: err}
}
func Validation(fields []FieldError) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeValidation,
		Message: "request validation failed", Fields: fields}
}

// As returns the *Error inside err, if any.
func As(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}
