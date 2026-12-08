// Package validator wraps go-playground/validator and turns its errors into
// apperror.FieldError values that use the JSON field names.
package validator

import (
	"errors"
	"reflect"
	"strings"

	"golang-template-v3.2/internal/shared/apperror"

	"github.com/go-playground/validator/v10"
	"github.com/shopspring/decimal"
)

var v = newValidator()

func newValidator() *validator.Validate {
	val := validator.New(validator.WithRequiredStructEnabled())
	// Report "owner_org_unit_id", not "OwnerOrgUnitID".
	val.RegisterTagNameFunc(func(f reflect.StructField) string {
		name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return f.Name
		}
		return name
	})
	// Rules for money / quantities held as decimal.Decimal.
	_ = val.RegisterValidation("dgte0", func(fl validator.FieldLevel) bool {
		d, ok := fl.Field().Interface().(decimal.Decimal)
		return ok && !d.IsNegative()
	})
	_ = val.RegisterValidation("dgt0", func(fl validator.FieldLevel) bool {
		d, ok := fl.Field().Interface().(decimal.Decimal)
		return ok && d.IsPositive()
	})
	// Lowercase dotted codes, e.g. "catalog.manage", "inventory.allow_negative_stock".
	_ = val.RegisterValidation("dotted", func(fl validator.FieldLevel) bool {
		s := fl.Field().String()
		if !strings.Contains(s, ".") {
			return false
		}
		for _, r := range s {
			if !(r == '.' || r == '_' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
				return false
			}
		}
		return true
	})
	return val
}

// Struct validates s and returns an *apperror.Error with per-field details.
func Struct(s any) error {
	err := v.Struct(s)
	if err == nil {
		return nil
	}
	var ves validator.ValidationErrors
	if !errors.As(err, &ves) {
		return apperror.BadRequest("invalid request").Wrap(err)
	}
	fields := make([]apperror.FieldError, 0, len(ves))
	for _, fe := range ves {
		fields = append(fields, apperror.FieldError{
			Field:   jsonPath(fe.Namespace()),
			Rule:    fe.Tag(),
			Message: message(fe),
		})
	}
	return apperror.Validation(fields)
}

// "CreateProductRequest.variants[0].sku" -> "variants[0].sku"
func jsonPath(ns string) string {
	if i := strings.Index(ns, "."); i >= 0 {
		return ns[i+1:]
	}
	return ns
}

func message(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "oneof":
		return "must be one of: " + fe.Param()
	case "max":
		return "must be at most " + fe.Param()
	case "min":
		return "must be at least " + fe.Param()
	case "uuid", "uuid4", "uuid7":
		return "must be a UUID"
	case "email":
		return "must be a valid email"
	case "dgte0":
		return "must be zero or greater"
	case "dgt0":
		return "must be greater than zero"
	case "dotted":
		return "must be a lowercase dotted code such as 'module.name'"
	default:
		return "failed rule '" + fe.Tag() + "'"
	}
}
