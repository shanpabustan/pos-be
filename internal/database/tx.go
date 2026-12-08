package database

import (
	"context"
	"database/sql"
	"errors"

	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/reqctx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Scope is the RLS session context for one transaction.
type Scope struct {
	TenantID      uuid.UUID
	UserID        string // "" when the caller is an API client
	LocationScope string // "*", "{uuid,...}" or "" (fail closed)
	// audit context (audit.audit_log columns)
	RequestID   string
	ClientIP    string
	APIClientID string
	TerminalID  string
}

// setScopeSQL uses set_config(..., true): it is the bind-parameter version of
// SET LOCAL and is transaction-scoped, so it is safe with PgBouncer in
// transaction mode and can never leak to the next user of the connection.
const setScopeSQL = `SELECT set_config('app.tenant_id', ?, true),
                            set_config('app.user_id', ?, true),
                            set_config('app.location_ids', ?, true),
                            set_config('app.request_id', ?, true),
                            set_config('app.client_ip', ?, true),
                            set_config('app.api_client_id', ?, true),
                            set_config('app.terminal_id', ?, true)`

var errNoTenant = errors.New("database: tenant transaction requested without a tenant in context")

// Tx runs fn in a read-write transaction scoped to the caller's tenant.
// Every repository call in a request must use the tx passed to fn.
func (d *DB) Tx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	s, err := scopeFrom(ctx)
	if err != nil {
		return err
	}
	return d.WithScope(ctx, s, false, fn)
}

// ReadTx is Tx with a READ ONLY transaction (cheaper, and routes cleanly to
// a replica later).
func (d *DB) ReadTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	s, err := scopeFrom(ctx)
	if err != nil {
		return err
	}
	return d.WithScope(ctx, s, true, fn)
}

// WithScope is the low-level form used where the request context is still
// being built (tenant middleware, API-key auth).
func (d *DB) WithScope(ctx context.Context, s Scope, readOnly bool, fn func(tx *gorm.DB) error) error {
	if s.TenantID == uuid.Nil {
		return apperror.Internal(errNoTenant)
	}
	opts := &sql.TxOptions{ReadOnly: readOnly}
	return d.App.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(setScopeSQL, s.TenantID.String(), s.UserID, s.LocationScope,
			s.RequestID, s.ClientIP, s.APIClientID, s.TerminalID).Error; err != nil {
			return err
		}
		return fn(tx)
	}, opts)
}

// PlatformTx runs fn on the BYPASSRLS pool. Every query inside MUST filter by
// tenant_id explicitly. Keep its use to the auth/provisioning modules.
func (d *DB) PlatformTx(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return d.Platform.WithContext(ctx).Transaction(fn)
}

func scopeFrom(ctx context.Context) (Scope, error) {
	rc := reqctx.From(ctx)
	if !rc.HasTenant() {
		return Scope{}, apperror.Internal(errNoTenant)
	}
	s := Scope{TenantID: rc.TenantID, UserID: rc.UserIDString(), LocationScope: rc.LocationScope,
		RequestID: rc.RequestID, ClientIP: rc.ClientIP, APIClientID: rc.APIClientIDString()}
	if rc.TerminalID != nil {
		s.TerminalID = rc.TerminalID.String()
	}
	return s, nil
}

// PlatformTenantTx runs fn on the BYPASSRLS pool with the RLS/audit settings
// of one tenant applied, for flows where the tenant is known only from a
// credential (device pairing, PIN login) or where global rows must be written
// with tenant rows atomically (creating users, provisioning). Queries inside
// MUST still filter by tenant_id: BYPASSRLS ignores the policies.
func (d *DB) PlatformTenantTx(ctx context.Context, tenantID uuid.UUID, fn func(tx *gorm.DB) error) error {
	rc := reqctx.From(ctx)
	s := Scope{TenantID: tenantID, LocationScope: reqctx.LocationScopeAll}
	if rc != nil {
		s.UserID, s.RequestID, s.ClientIP = rc.UserIDString(), rc.RequestID, rc.ClientIP
		if rc.TerminalID != nil {
			s.TerminalID = rc.TerminalID.String()
		}
	}
	return d.PlatformTx(ctx, func(tx *gorm.DB) error {
		if err := tx.Exec(setScopeSQL, s.TenantID.String(), s.UserID, s.LocationScope,
			s.RequestID, s.ClientIP, s.APIClientID, s.TerminalID).Error; err != nil {
			return err
		}
		return fn(tx)
	})
}
