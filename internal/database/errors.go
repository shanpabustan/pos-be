package database

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"golang-template-v3.2/internal/shared/apperror"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// MapError converts driver/GORM errors into *apperror.Error. It is called by
// the global HTTP error handler, so repositories can simply return err.
//
// The schema raises meaningful errors itself (policy guard 42501, EXCLUDE
// overlaps, RAISE EXCEPTION in numbering/pricing functions); this is where
// they become HTTP statuses.
func MapError(err error) *apperror.Error {
	if err == nil {
		return nil
	}
	if ae, ok := apperror.As(err); ok {
		return ae
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NotFound("record").Wrap(err)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return apperror.New(http.StatusGatewayTimeout, apperror.CodeTimeout, "the request timed out").Wrap(err)
	}
	if errors.Is(err, context.Canceled) {
		return apperror.New(499, apperror.CodeTimeout, "the request was cancelled").Wrap(err)
	}

	var pg *pgconn.PgError
	if !errors.As(err, &pg) {
		return apperror.Internal(err)
	}
	switch pg.Code {
	case "42501": // insufficient_privilege
		if strings.HasPrefix(pg.Message, "policy ") { // org.tg_enforce_policy
			return apperror.New(http.StatusForbidden, apperror.CodePolicyViolation, pg.Message).Wrap(err)
		}
		// RLS WITH CHECK failure or a missing GRANT: never expose details.
		return apperror.Forbidden("operation not permitted").Wrap(err)
	case "23505": // unique_violation
		return apperror.New(http.StatusConflict, apperror.CodeDuplicate,
			"a record with the same unique value already exists ("+pg.ConstraintName+")").Wrap(err)
	case "23503": // foreign_key_violation
		if strings.Contains(pg.Detail, "is still referenced") {
			return apperror.Conflict("the record is still in use and cannot be removed").Wrap(err)
		}
		return apperror.BusinessRule("a referenced record does not exist (" + pg.ConstraintName + ")").Wrap(err)
	case "23514": // check_violation
		return apperror.BusinessRule("the value breaks rule " + pg.ConstraintName).Wrap(err)
	case "23502": // not_null_violation
		return apperror.BusinessRule("column " + pg.ColumnName + " is required").Wrap(err)
	case "23P01": // exclusion_violation (overlapping dated rows / sequence blocks)
		return apperror.Conflict("the record overlaps an existing one (" + pg.ConstraintName + ")").Wrap(err)
	case "P0001": // raise_exception from our PL/pgSQL functions/triggers
		return apperror.BusinessRule(pg.Message).Wrap(err)
	case "22P02", "22007", "22008", "22003": // bad text repr / datetime / numeric out of range
		return apperror.BadRequest("invalid value: " + pg.Message).Wrap(err)
	case "40001", "40P01": // serialization_failure, deadlock_detected
		return apperror.New(http.StatusConflict, apperror.CodeConflict, "concurrent update; please retry").Wrap(err)
	case "57014": // query_canceled (statement_timeout or ctx cancel)
		return apperror.New(http.StatusGatewayTimeout, apperror.CodeTimeout, "the request timed out").Wrap(err)
	case "53300", "57P01", "57P03": // too_many_connections, admin_shutdown, cannot_connect_now
		return apperror.New(http.StatusServiceUnavailable, apperror.CodeServiceUnavailable,
			"database temporarily unavailable").Wrap(err)
	}
	return apperror.Internal(err)
}
