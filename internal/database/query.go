package database

import (
	"golang-template-v3.2/internal/shared/apperror"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ScanOne runs a raw query that must return exactly one row.
// Zero rows -> 404 for the named entity.
func ScanOne(q *gorm.DB, dst any, entity string) error {
	res := q.Scan(dst)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return apperror.NotFound(entity)
	}
	return nil
}

// ScanAll runs a raw query into a slice.
func ScanAll(q *gorm.DB, dst any) error { return q.Scan(dst).Error }

// UpdateVersioned runs an UPDATE ... WHERE tenant_id = .. AND id = .. AND
// version = .. RETURNING ... query. When nothing is returned it tells a stale
// version (409) apart from a missing row (404) with existsSQL.
//
// The touch trigger (app.tg_touch_row) bumps version, so callers never set it.
func UpdateVersioned(tx *gorm.DB, dst any, entity string, updateSQL string, updateArgs []any, existsSQL string, existsArgs ...any) error {
	res := tx.Raw(updateSQL, updateArgs...).Scan(dst)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	var exists bool
	if err := tx.Raw(existsSQL, existsArgs...).Scan(&exists).Error; err != nil {
		return err
	}
	if exists {
		return apperror.VersionConflict()
	}
	return apperror.NotFound(entity)
}

// IDRow scans a single "id" column. (GORM cannot scan one uuid column
// straight into uuid.UUID: it treats the [16]byte array as a byte slice.)
type IDRow struct {
	ID uuid.UUID `gorm:"column:id"`
}

// ScanID runs a query returning one row with an "id" column.
func ScanID(q *gorm.DB, entity string) (uuid.UUID, error) {
	var r IDRow
	err := ScanOne(q, &r, entity)
	return r.ID, err
}
