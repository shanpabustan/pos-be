// Package reqctx carries "who is calling, for which tenant, with what scope"
// from the middleware to services and the database layer via context.Context.
//
// Services never read HTTP headers; they call reqctx.From(ctx). The database
// layer turns it into app.tenant_id / app.user_id / app.location_ids for RLS.
package reqctx

import (
	"context"

	"github.com/google/uuid"
)

type PrincipalType string

const (
	PrincipalUser      PrincipalType = "user"
	PrincipalAPIClient PrincipalType = "api_client"
	// PrincipalPlatformAdmin is a platform-console user (no tenant).
	PrincipalPlatformAdmin PrincipalType = "platform_admin"
)

// LocationScopeAll is the value of app.location_ids for HQ/admin scopes.
const LocationScopeAll = "*"

type RequestContext struct {
	RequestID  string
	ClientIP   string
	TerminalID *uuid.UUID // optional X-Terminal-ID header (POS devices); audit only

	Principal   PrincipalType
	UserID      uuid.UUID // zero for API clients
	APIClientID uuid.UUID // zero for users
	// ScopeOrgUnitID is the org node an API client is limited to.
	ScopeOrgUnitID uuid.UUID

	TenantID          uuid.UUID
	MembershipID      uuid.UUID
	DefaultLocationID *uuid.UUID

	// LocationScope is "*" (whole tenant), a Postgres uuid[] literal such as
	// "{a,b}", or "" (no locations: fail closed).
	LocationScope string

	// PlatformRole is set for platform-console requests (super_admin | support | billing).
	PlatformRole string
	// SupportSessionID is set when a platform admin acts inside the tenant.
	SupportSessionID *uuid.UUID

	Permissions map[string]struct{} // codes granted on at least one org node
	Modules     map[string]struct{} // enabled platform.tenant_features
}

func (rc *RequestContext) HasTenant() bool { return rc != nil && rc.TenantID != uuid.Nil }

// Can reports whether the caller holds the permission somewhere in the tenant.
// Use it for coarse route gating; check node-level scope with authz.RequireAt.
func (rc *RequestContext) Can(perm string) bool {
	if rc == nil {
		return false
	}
	_, ok := rc.Permissions[perm]
	return ok
}

func (rc *RequestContext) HasModule(code string) bool {
	if rc == nil {
		return false
	}
	_, ok := rc.Modules[code]
	return ok
}

func (rc *RequestContext) SeesAllLocations() bool {
	return rc != nil && rc.LocationScope == LocationScopeAll
}

// APIClientIDString is what goes into app.api_client_id ("" for users).
func (rc *RequestContext) APIClientIDString() string {
	if rc == nil || rc.APIClientID == uuid.Nil {
		return ""
	}
	return rc.APIClientID.String()
}

// UserIDString is what goes into app.user_id ("" for API clients).
func (rc *RequestContext) UserIDString() string {
	if rc == nil || rc.UserID == uuid.Nil {
		return ""
	}
	return rc.UserID.String()
}

type ctxKey struct{}

func With(ctx context.Context, rc *RequestContext) context.Context {
	return context.WithValue(ctx, ctxKey{}, rc)
}

// From returns the request context, or nil outside a request.
func From(ctx context.Context) *RequestContext {
	rc, _ := ctx.Value(ctxKey{}).(*RequestContext)
	return rc
}
