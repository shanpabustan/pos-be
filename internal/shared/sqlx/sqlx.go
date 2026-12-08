// Package sqlx holds tiny helpers shared by repositories: optional values
// for COALESCE-style SQL, and JSON parameters.
package sqlx

import (
	"encoding/json"

	"golang-template-v3.2/internal/shared/pgtype"
)

// Str turns "" into SQL NULL.
func Str(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// JSON turns an omitted/null jsonb field into SQL NULL (COALESCE keeps the
// current value or the column default).
func JSON(b pgtype.JSON) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}

// Marshal encodes v as a jsonb parameter ("null" when v is nil).
func Marshal(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// OrEmpty returns a non-nil slice so JSON shows [] instead of null.
func OrEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
