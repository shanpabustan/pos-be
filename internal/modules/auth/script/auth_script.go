// Package script holds the auth module's SQL. Statements marked [PLATFORM]
// run on the BYPASSRLS pool and MUST filter by tenant explicitly; the others
// run inside a tenant transaction (RLS applies).
package script

// [PLATFORM] Credentials are readable only by app_platform (column grants).
const FindUserCredentialByEmail = `
SELECT id, email::text AS email, display_name, password_hash, status
  FROM iam.users
 WHERE email = ?::citext`

// [PLATFORM]
const FindUserByID = `
SELECT id, email::text AS email, phone, display_name, locale, status
  FROM iam.users
 WHERE id = ?`

// [PLATFORM]
const TouchLastLogin = `UPDATE iam.users SET last_login_at = now() WHERE id = ?`

// [PLATFORM] Active memberships of a user in active tenants.
const ListMembershipsForUser = `
SELECT m.id AS membership_id, t.id AS tenant_id, t.slug::text AS tenant_slug,
       t.name AS tenant_name, t.status AS tenant_status, m.default_location_id
  FROM iam.tenant_memberships m
  JOIN platform.tenants t ON t.id = m.tenant_id
 WHERE m.user_id = ? AND m.status = 'active' AND t.status IN ('trial', 'active')
   AND NOT m.is_platform_support -- support sessions are opened from the console only
 ORDER BY t.name`

// [PLATFORM]
const FindMembershipForUserInTenant = `
SELECT m.id AS membership_id, t.id AS tenant_id, t.slug::text AS tenant_slug,
       t.name AS tenant_name, t.status AS tenant_status, m.default_location_id
  FROM iam.tenant_memberships m
  JOIN platform.tenants t ON t.id = m.tenant_id
 WHERE m.user_id = ? AND m.tenant_id = ?
   AND m.status = 'active' AND t.status IN ('trial', 'active')
   AND NOT m.is_platform_support`

// [PLATFORM]
const FindMembershipForUserBySlug = `
SELECT m.id AS membership_id, t.id AS tenant_id, t.slug::text AS tenant_slug,
       t.name AS tenant_name, t.status AS tenant_status, m.default_location_id
  FROM iam.tenant_memberships m
  JOIN platform.tenants t ON t.id = m.tenant_id
 WHERE m.user_id = ? AND t.slug = ?::citext
   AND m.status = 'active' AND t.status IN ('trial', 'active')
   AND NOT m.is_platform_support`

// [TENANT] Per-request authorization snapshot: location scope (for
// app.location_ids), permission codes and enabled modules, in one round trip.
// accessible_location_ids() returns NULL only for a tenant-root scope => '*'.
const ResolveMembership = `
SELECT m.id AS membership_id,
       m.default_location_id,
       COALESCE(iam.accessible_location_ids(m.id)::text, '*') AS location_scope,
       COALESCE((SELECT string_agg(DISTINCT rp.permission_code, ',')
                   FROM iam.membership_roles mr
                   JOIN iam.role_permissions rp
                     ON rp.tenant_id = mr.tenant_id AND rp.role_id = mr.role_id
                  WHERE mr.tenant_id = m.tenant_id AND mr.membership_id = m.id
                    AND mr.valid_from <= now()
                    AND (mr.valid_to IS NULL OR mr.valid_to > now())), '') AS permissions,
       COALESCE((SELECT string_agg(x.code, ',')
                   FROM (SELECT f.module_code AS code FROM platform.tenant_features f
                          WHERE f.tenant_id = m.tenant_id AND f.is_enabled
                         UNION
                         SELECT pm.code FROM platform.modules pm WHERE pm.is_core) x), '') AS modules
  FROM iam.tenant_memberships m
  JOIN platform.tenants t ON t.id = m.tenant_id
  JOIN iam.users u        ON u.id = m.user_id
 WHERE m.tenant_id = app.current_tenant_id()
   AND m.id = ? AND m.user_id = ?
   AND m.status = 'active' AND u.status = 'active'
   AND t.status IN ('trial', 'active')`

// [PLATFORM] Look up an API key by its public prefix.
const FindAPIKeyByPrefix = `
SELECT k.tenant_id, k.id AS key_id, k.key_hash, c.id AS api_client_id,
       c.org_unit_id, (ou.parent_id IS NULL) AS is_root,
       array_to_string(c.scopes, ',') AS scopes, t.status AS tenant_status
  FROM iam.api_keys k
  JOIN iam.api_clients c ON c.tenant_id = k.tenant_id AND c.id = k.api_client_id
  JOIN org.org_units ou  ON ou.tenant_id = c.tenant_id AND ou.id = c.org_unit_id
  JOIN platform.tenants t ON t.id = k.tenant_id
 WHERE k.key_prefix = ?
   AND k.revoked_at IS NULL
   AND (k.expires_at IS NULL OR k.expires_at > now())
   AND c.status = 'active'`

// [TENANT] Location scope + modules for an API client limited to an org subtree.
const APIClientScope = `
SELECT CASE WHEN s.parent_id IS NULL THEN '*'
            ELSE COALESCE((SELECT array_agg(l.id)::text
                             FROM org.locations l
                             JOIN org.org_units lu ON lu.tenant_id = l.tenant_id AND lu.id = l.org_unit_id
                            WHERE l.tenant_id = s.tenant_id AND lu.path <@ s.path), '{}')
       END AS location_scope,
       COALESCE((SELECT string_agg(x.code, ',')
                   FROM (SELECT f.module_code AS code FROM platform.tenant_features f
                          WHERE f.tenant_id = s.tenant_id AND f.is_enabled
                         UNION
                         SELECT pm.code FROM platform.modules pm WHERE pm.is_core) x), '') AS modules
  FROM org.org_units s
 WHERE s.tenant_id = app.current_tenant_id() AND s.id = ?`

// [PLATFORM] Throttled so a busy integration doesn't write on every call.
const TouchAPIKey = `
UPDATE iam.api_keys SET last_used_at = now()
 WHERE tenant_id = ? AND id = ?
   AND (last_used_at IS NULL OR last_used_at < now() - interval '5 minutes')`
