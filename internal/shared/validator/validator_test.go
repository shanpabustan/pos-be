package validator

import (
	"testing"

	"golang-template-v3.2/internal/shared/apperror"

	"github.com/shopspring/decimal"
)

type line struct {
	SKU string          `json:"sku" validate:"required"`
	Qty decimal.Decimal `json:"qty" validate:"dgt0"`
}

type req struct {
	Code  string `json:"code" validate:"required,dotted"`
	Lines []line `json:"lines" validate:"required,min=1,dive"`
}

func TestStructReportsJSONPaths(t *testing.T) {
	err := Struct(req{Code: "Bad Code", Lines: []line{{SKU: "", Qty: decimal.Zero}}})
	ae, ok := apperror.As(err)
	if !ok || ae.Code != apperror.CodeValidation {
		t.Fatalf("expected validation error, got %v", err)
	}
	got := map[string]string{}
	for _, f := range ae.Fields {
		got[f.Field] = f.Rule
	}
	want := map[string]string{"code": "dotted", "lines[0].sku": "required", "lines[0].qty": "dgt0"}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("field %s: got rule %q want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestStructOK(t *testing.T) {
	if err := Struct(req{Code: "inventory.allow_negative_stock", Lines: []line{{SKU: "A", Qty: decimal.NewFromInt(2)}}}); err != nil {
		t.Fatal(err)
	}
}
