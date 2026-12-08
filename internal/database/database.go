// Package database owns the ONLY sanctioned way to run tenant queries:
// DB.Tx / DB.ReadTx, which set the RLS session context (app.tenant_id,
// app.user_id, app.location_ids) inside a transaction.
//
// It does not open connections itself: it reuses the pools that the
// template's pkg/config.PostgreSQLConnect() put in config.DBConnList, and
// names them by the <KEY> of DB_<n>_NAME_<KEY>.
package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"

	appconfig "golang-template-v3.2/internal/config"
	"golang-template-v3.2/pkg/config"
	encrypDecryptV1 "golang-template-v3.2/pkg/middleware/encryption/v1"

	"gorm.io/gorm"
)

type DB struct {
	// App connects as app_user (NOBYPASSRLS). Use it through Tx/ReadTx only.
	App *gorm.DB
	// Platform connects as app_platform (BYPASSRLS). Only for work that must
	// happen before a tenant is known: login, API-key lookup, provisioning.
	Platform *gorm.DB

	all map[string]*gorm.DB
}

// FromTemplate names the connections in config.DBConnList and picks the
// App/Platform pools. Call it after config.PostgreSQLConnect().
func FromTemplate(cfg *appconfig.Config, log *slog.Logger) (*DB, error) {
	keys, err := templateKeys()
	if err != nil {
		return nil, err
	}
	if len(keys) != len(config.DBConnList) {
		return nil, fmt.Errorf("expected %d database connections from config.PostgreSQLConnect, found %d (did it fail at startup?)",
			len(keys), len(config.DBConnList))
	}

	d := &DB{all: map[string]*gorm.DB{}}
	for i, key := range keys {
		if _, dup := d.all[key]; dup {
			return nil, fmt.Errorf("database key %q is configured on two hosts", key)
		}
		g := config.DBConnList[i]
		if sqlDB, err := g.DB(); err == nil {
			sqlDB.SetMaxOpenConns(cfg.DBMaxOpen)
			sqlDB.SetMaxIdleConns(cfg.DBMaxIdle)
			sqlDB.SetConnMaxLifetime(cfg.DBMaxLifetime)
		}
		d.all[key] = g
		log.Info("database pool registered", "key", key, "index", i)
	}

	var ok bool
	if d.App, ok = d.all[cfg.DBAppKey]; !ok {
		return nil, fmt.Errorf("no database target %q (set DB_<n>_NAME_%s; it must connect as app_user)", cfg.DBAppKey, cfg.DBAppKey)
	}
	if d.Platform, ok = d.all[cfg.DBPlatformKey]; !ok {
		return nil, fmt.Errorf("no database target %q (set DB_<n>_NAME_%s; it must connect as app_platform)", cfg.DBPlatformKey, cfg.DBPlatformKey)
	}
	return d, nil
}

// templateKeys returns the <KEY> of every connection in the exact order
// config.PostgreSQLConnect appends to DBConnList: hosts sorted by number,
// then the host's DB_<n>_NAME_* variables in environment order, skipping
// empty values and names that decrypt to "" (same filters as the template).
func templateKeys() ([]string, error) {
	secret := strings.TrimSpace(os.Getenv("SECRET_KEY"))
	hostSet := map[int]bool{}
	for _, env := range os.Environ() {
		name := strings.SplitN(env, "=", 2)[0]
		if strings.HasPrefix(name, "POSTGRES_HOST_") {
			var n int
			if _, err := fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(name, "POSTGRES_HOST_")), "%d", &n); err == nil {
				hostSet[n] = true
			}
		}
	}
	hosts := make([]int, 0, len(hostSet))
	for n := range hostSet {
		hosts = append(hosts, n)
	}
	sort.Ints(hosts)

	var keys []string
	for _, n := range hosts {
		prefix := fmt.Sprintf("DB_%d_NAME_", n)
		for _, env := range os.Environ() {
			if !strings.HasPrefix(env, prefix) {
				continue
			}
			parts := strings.SplitN(env, "=", 2)
			if len(parts) != 2 || strings.TrimSpace(parts[1]) == "" {
				continue
			}
			name, err := encrypDecryptV1.DecryptV1(strings.TrimSpace(parts[1]), secret)
			if err != nil {
				return nil, fmt.Errorf("decrypt %s: %w", parts[0], err)
			}
			if name == "" {
				continue
			}
			keys = append(keys, strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(parts[0], prefix))))
		}
	}
	return keys, nil
}

// Get returns any extra configured pool by key (e.g. a reporting replica).
func (d *DB) Get(key string) (*gorm.DB, bool) {
	g, ok := d.all[key]
	return g, ok
}

func (d *DB) Ping(ctx context.Context) error {
	var errs []error
	for key, g := range d.all {
		sqlDB, err := g.DB()
		if err == nil {
			err = sqlDB.PingContext(ctx)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", key, err))
		}
	}
	return errors.Join(errs...)
}
