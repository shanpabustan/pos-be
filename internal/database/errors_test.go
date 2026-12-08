package database

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"golang-template-v3.2/internal/shared/apperror"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func TestMapError(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   apperror.Code
	}{
		{"policy guard", &pgconn.PgError{Code: "42501", Message: "policy pricing.price: overrides locked above org unit x"}, http.StatusForbidden, apperror.CodePolicyViolation},
		{"rls with check", &pgconn.PgError{Code: "42501", Message: "new row violates row-level security policy"}, http.StatusForbidden, apperror.CodeForbidden},
		{"unique", &pgconn.PgError{Code: "23505", ConstraintName: "products_tenant_id_code_key"}, http.StatusConflict, apperror.CodeDuplicate},
		{"fk missing", &pgconn.PgError{Code: "23503", Detail: "Key is not present in table"}, http.StatusUnprocessableEntity, apperror.CodeBusinessRule},
		{"fk in use", &pgconn.PgError{Code: "23503", Detail: "Key is still referenced from table"}, http.StatusConflict, apperror.CodeConflict},
		{"exclusion", &pgconn.PgError{Code: "23P01"}, http.StatusConflict, apperror.CodeConflict},
		{"raise", &pgconn.PgError{Code: "P0001", Message: "document sequence exhausted"}, http.StatusUnprocessableEntity, apperror.CodeBusinessRule},
		{"wrapped pg", fmt.Errorf("repo: %w", &pgconn.PgError{Code: "23514"}), http.StatusUnprocessableEntity, apperror.CodeBusinessRule},
		{"not found", gorm.ErrRecordNotFound, http.StatusNotFound, apperror.CodeNotFound},
		{"timeout", context.DeadlineExceeded, http.StatusGatewayTimeout, apperror.CodeTimeout},
		{"app error passthrough", apperror.VersionConflict(), http.StatusConflict, apperror.CodeVersionConflict},
		{"unknown", fmt.Errorf("boom"), http.StatusInternalServerError, apperror.CodeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := MapError(tc.err)
			if got.Status != tc.status || got.Code != tc.code {
				t.Fatalf("got %d %s, want %d %s", got.Status, got.Code, tc.status, tc.code)
			}
		})
	}
	// RLS failures must never leak the Postgres message.
	if got := MapError(&pgconn.PgError{Code: "42501", Message: "permission denied for table secret"}); got.Message != "operation not permitted" {
		t.Fatalf("leaked message: %q", got.Message)
	}
}
