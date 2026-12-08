// Package authz performs node-level permission checks inside a tenant
// transaction. Route middleware (middleware.RequirePermission) answers "does
// the caller hold X anywhere?"; RequireAt answers "does the caller hold X at
// THIS org node?" (roles are granted on subtrees: iam.membership_roles).
package authz

import (
	"context"

	"golang-template-v3.2/internal/shared/apperror"
	"golang-template-v3.2/internal/shared/reqctx"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const (
	membershipCheckSQL = `SELECT iam.has_permission(?::uuid, ?, ?::uuid)`
	apiClientCheckSQL  = `SELECT org.is_ancestor_or_self(?::uuid, ?::uuid)`
)

// RequireAt returns 403 unless the caller holds perm at orgUnitID (or above).
func RequireAt(ctx context.Context, tx *gorm.DB, perm string, orgUnitID uuid.UUID) error {
	rc := reqctx.From(ctx)
	if !rc.Can(perm) {
		return denied(perm)
	}
	var ok bool
	var err error
	switch rc.Principal {
	case reqctx.PrincipalUser:
		err = tx.Raw(membershipCheckSQL, rc.MembershipID, perm, orgUnitID).Scan(&ok).Error
	case reqctx.PrincipalAPIClient:
		// API clients hold flat scopes; their reach is their org subtree.
		err = tx.Raw(apiClientCheckSQL, rc.ScopeOrgUnitID, orgUnitID).Scan(&ok).Error
	}
	if err != nil {
		return err
	}
	if !ok {
		return denied(perm)
	}
	return nil
}

// RequireLocation returns 403 when a location is outside the caller's scope.
// Location-bound tables also enforce this through RLS from Phase 2 onward;
// this check gives a clear error instead of an empty result.
func RequireLocation(ctx context.Context, locationID uuid.UUID) error {
	rc := reqctx.From(ctx)
	if rc.SeesAllLocations() {
		return nil
	}
	if rc != nil && containsUUID(rc.LocationScope, locationID) {
		return nil
	}
	return apperror.Forbidden("location is outside your access scope")
}

func denied(perm string) error {
	return apperror.Forbidden("missing permission '" + perm + "' for this org unit")
}

// containsUUID checks membership in a "{a,b,c}" literal without allocating.
func containsUUID(literal string, id uuid.UUID) bool {
	s := id.String()
	n := len(s)
	for i := 0; i+n <= len(literal); i++ {
		if literal[i:i+n] == s && (i == 0 || literal[i-1] == '{' || literal[i-1] == ',') &&
			(i+n == len(literal) || literal[i+n] == '}' || literal[i+n] == ',') {
			return true
		}
	}
	return false
}
