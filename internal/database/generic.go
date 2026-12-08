package database

import (
	"context"

	"golang-template-v3.2/internal/shared/pagination"

	"gorm.io/gorm"
)

// Read runs fn in a read-only tenant transaction and returns its result.
func Read[T any](ctx context.Context, db *DB, fn func(tx *gorm.DB) (T, error)) (out T, err error) {
	err = db.ReadTx(ctx, func(tx *gorm.DB) error {
		out, err = fn(tx)
		return err
	})
	return
}

// Write runs fn in a read-write tenant transaction and returns its result.
func Write[T any](ctx context.Context, db *DB, fn func(tx *gorm.DB) (T, error)) (out T, err error) {
	err = db.Tx(ctx, func(tx *gorm.DB) error {
		out, err = fn(tx)
		return err
	})
	return
}

// Paged runs a list query that fetched p.FetchLimit() rows and trims the
// look-ahead row into pagination meta.
func Paged[T any](ctx context.Context, db *DB, p pagination.Params, fn func(tx *gorm.DB) ([]T, error)) ([]T, pagination.Meta, error) {
	rows, err := Read(ctx, db, fn)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	items, meta := pagination.Trim(rows, p)
	return items, meta, nil
}
