// Package script: platform console SQL. Everything here runs on the
// app_platform pool (BYPASSRLS): filter by tenant explicitly.
package script

// ------------------------------------------------------------------ admins --

const AdminCredential = `
SELECT u.id AS user_id, u.password_hash, u.status AS user_status, a.role, a.status AS admin_status
  FROM iam.users u
  LEFT JOIN platform.platform_admins a ON a.user_id = u.id
 WHERE u.email = ?::citext`

const adminCols = `
SELECT a.user_id, u.email::text AS email, u.display_name, a.role, a.status, u.last_login_at, a.created_at, a.version
  FROM platform.platform_admins a JOIN iam.users u ON u.id = a.user_id`

const ActiveAdminRole = `SELECT a.role FROM platform.platform_admins a JOIN iam.users u ON u.id = a.user_id
 WHERE a.user_id = ? AND a.status = 'active' AND u.status = 'active'`

const GetAdmin = adminCols + ` WHERE a.user_id = ?`

const ListAdmins = adminCols + ` ORDER BY a.role, u.display_name`

const TouchLogin = `UPDATE iam.users SET last_login_at = now() WHERE id = ?`

const FindUserByEmail = `SELECT id FROM iam.users WHERE email = ?::citext`

const InsertUser = `INSERT INTO iam.users (email, display_name, password_hash, status)
VALUES (?::citext, ?, ?, 'active') RETURNING id`

const InsertAdmin = `INSERT INTO platform.platform_admins (user_id, role) VALUES (?, ?)`

const UpdateAdmin = `UPDATE platform.platform_admins
   SET role = COALESCE(?, role), status = COALESCE(?, status)
 WHERE user_id = ? AND version = ? RETURNING user_id AS id`

const AdminExists = `SELECT EXISTS (SELECT 1 FROM platform.platform_admins WHERE user_id = ?)`

const CountActiveSuperAdmins = `SELECT count(*) FROM platform.platform_admins a JOIN iam.users u ON u.id = a.user_id
 WHERE a.role = 'super_admin' AND a.status = 'active' AND u.status = 'active' AND a.user_id <> ?`

// ----------------------------------------------------------------- tenants --

const tenantCols = `
SELECT t.id, t.slug::text AS slug, t.name, t.status, t.suspended_reason, t.country_code, t.base_currency, t.default_timezone,
       t.default_locale, p.code::text AS plan_code, s.status AS subscription_status, s.current_period_end,
       (SELECT count(*) FROM org.locations l WHERE l.tenant_id = t.id AND l.status <> 'closed') AS locations,
       (SELECT count(*) FROM org.terminals x WHERE x.tenant_id = t.id AND x.status <> 'retired') AS terminals,
       (SELECT count(*) FROM iam.terminal_devices d WHERE d.tenant_id = t.id AND d.revoked_at IS NULL) AS paired_devices,
       (SELECT count(*) FROM iam.tenant_memberships m WHERE m.tenant_id = t.id AND m.status = 'active'
                                                    AND NOT m.is_platform_support) AS members,
       t.created_at, t.version
  FROM platform.tenants t
  LEFT JOIN platform.tenant_subscriptions s ON s.tenant_id = t.id AND s.status IN ('trialing','active','past_due')
  LEFT JOIN platform.plans p ON p.id = s.plan_id`

const ListTenants = tenantCols + `
 WHERE (?::text IS NULL OR t.status = ?)
   AND (?::text IS NULL OR t.name ILIKE '%' || ? || '%' OR t.slug::text ILIKE '%' || ? || '%')
 ORDER BY t.created_at DESC
 LIMIT ? OFFSET ?`

const GetTenant = tenantCols + ` WHERE t.id = ?`

const TenantFeatures = `
SELECT m.code, m.name, m.is_core, m.depends_on,
       (m.is_core OR COALESCE(f.is_enabled, false)) AS enabled
  FROM platform.modules m
  LEFT JOIN platform.tenant_features f ON f.tenant_id = ? AND f.module_code = m.code
 ORDER BY m.is_core DESC, m.code`

const TenantOwners = `
SELECT DISTINCT m.id AS membership_id, u.id AS user_id, u.email::text AS email, u.display_name, m.status
  FROM iam.tenant_memberships m
  JOIN iam.users u ON u.id = m.user_id
  JOIN iam.membership_roles mr ON mr.tenant_id = m.tenant_id AND mr.membership_id = m.id
  JOIN iam.roles r ON r.tenant_id = mr.tenant_id AND r.id = mr.role_id
 WHERE m.tenant_id = ? AND r.code = 'owner' AND NOT m.is_platform_support`

const Provision = `SELECT platform.provision_tenant(?::jsonb)::text AS result`

const UpdateTenant = `
UPDATE platform.tenants
   SET name = COALESCE(?, name), status = COALESCE(?, status),
       suspended_reason = CASE WHEN ? = 'suspended' THEN 'manual' WHEN ? IN ('trial', 'active') THEN NULL
                               ELSE suspended_reason END,
       default_timezone = COALESCE(?, default_timezone), default_locale = COALESCE(?, default_locale),
       closed_at = CASE WHEN ? = 'closed' THEN COALESCE(closed_at, now()) ELSE closed_at END
 WHERE id = ? AND version = ? RETURNING id`

const TenantExists = `SELECT EXISTS (SELECT 1 FROM platform.tenants WHERE id = ?)`

const ModuleInfo = `SELECT code, is_core, depends_on FROM platform.modules`

const UpsertFeature = `
INSERT INTO platform.tenant_features (tenant_id, module_code, is_enabled) VALUES (?, ?, ?)
ON CONFLICT (tenant_id, module_code) DO UPDATE SET is_enabled = EXCLUDED.is_enabled
 WHERE platform.tenant_features.is_enabled IS DISTINCT FROM EXCLUDED.is_enabled`

const EnabledModules = `SELECT module_code FROM platform.tenant_features WHERE tenant_id = ? AND is_enabled`

// Members of a tenant (all of them, so their cached permission snapshot can be dropped).
const TenantMembershipIDs = `SELECT id FROM iam.tenant_memberships WHERE tenant_id = ?`

// ------------------------------------------------------------------- plans --

const ListPlans = `
SELECT p.id, p.code::text AS code, p.name, p.limits, p.included_modules, p.is_active,
       p.price, p.currency_code, p.billing_period, p.trial_days, p.grace_days, p.description, p.version,
       (SELECT count(*) FROM platform.tenant_subscriptions s
         WHERE s.plan_id = p.id AND s.status IN ('trialing','active','past_due')) AS tenants
  FROM platform.plans p ORDER BY p.is_active DESC, p.name`

const InsertPlan = `INSERT INTO platform.plans (code, name, limits, included_modules, price, currency_code,
                            billing_period, trial_days, grace_days, description)
VALUES (?, ?, ?::jsonb, ?::text[], ?, COALESCE(NULLIF(?, ''), 'PHP'), COALESCE(NULLIF(?, ''), 'monthly'),
        COALESCE(?, 30), COALESCE(?, 7), NULLIF(?, '')) RETURNING id`

const PlanByCode = `SELECT id, code::text AS code, name, limits, included_modules, is_active, 0 AS tenants,
       price, currency_code, billing_period, trial_days, grace_days, description, version
  FROM platform.plans WHERE code = ?::citext`

const ChangePlan = `SELECT platform.change_plan(?, ?, ?::text, ?::timestamptz, ?::uuid) AS id`

// -------------------------------------------------------- support sessions --

const OpenSupport = `SELECT id FROM platform.open_support_session(?, ?, ?, ?)`
const EndSupport = `SELECT id FROM platform.end_support_session(?)`

const supportCols = `
SELECT s.id, s.tenant_id, t.slug::text AS tenant_slug, t.name AS tenant_name, s.admin_user_id,
       u.email::text AS admin_email, s.membership_id, s.reason, s.started_at, s.expires_at, s.ended_at,
       (s.ended_at IS NULL AND s.expires_at > now()) AS active
  FROM platform.support_sessions s
  JOIN platform.tenants t ON t.id = s.tenant_id
  JOIN iam.users u ON u.id = s.admin_user_id`

const GetSupport = supportCols + ` WHERE s.id = ?`

const ListSupport = supportCols + `
 WHERE (?::uuid IS NULL OR s.tenant_id = ?)
   AND (NOT ? OR (s.ended_at IS NULL AND s.expires_at > now()))
 ORDER BY s.started_at DESC LIMIT ? OFFSET ?`

// --------------------------------------------------------------- terminals --

const ListTerminals = `
SELECT t.id, t.location_id, l.code::text AS location_code, l.name AS location_name, t.code::text AS code, t.name,
       t.terminal_type, t.status, t.app_version, t.last_seen_at,
       d.id AS device_id, d.name AS device_name, d.paired_at AS device_paired_at, d.last_seen_at AS device_last_seen_at,
       EXISTS (SELECT 1 FROM iam.terminal_pairing_codes c WHERE c.tenant_id = t.tenant_id AND c.terminal_id = t.id
                AND c.used_at IS NULL AND c.expires_at > now()) AS open_pairing_code
  FROM org.terminals t
  JOIN org.locations l ON l.tenant_id = t.tenant_id AND l.id = t.location_id
  LEFT JOIN iam.terminal_devices d ON d.tenant_id = t.tenant_id AND d.terminal_id = t.id AND d.revoked_at IS NULL
 WHERE t.tenant_id = ?
 ORDER BY l.code, t.code`

const RevokeDevice = `UPDATE iam.terminal_devices SET revoked_at = now(), revoked_by = ?
 WHERE tenant_id = ? AND id = ? AND revoked_at IS NULL RETURNING key_prefix`

// ------------------------------------------------------------------- audit --

const InsertAudit = `
INSERT INTO platform.admin_audit (admin_user_id, action, subject_tenant_id, target_type, target_id, details, request_id, client_ip)
VALUES (?, ?, ?, NULLIF(?, ''), ?, ?::jsonb, NULLIF(?, ''), NULLIF(?, ''))`

const ListAudit = `
SELECT a.id, a.admin_user_id, u.email::text AS admin_email, a.action, a.subject_tenant_id AS tenant_id,
       t.slug::text AS tenant_slug,
       a.target_type, a.target_id, a.details, a.request_id, a.client_ip, a.created_at
  FROM platform.admin_audit a
  JOIN iam.users u ON u.id = a.admin_user_id
  LEFT JOIN platform.tenants t ON t.id = a.subject_tenant_id
 WHERE (?::uuid IS NULL OR a.subject_tenant_id = ?)
   AND (?::uuid IS NULL OR a.admin_user_id = ?)
   AND (?::text IS NULL OR a.action LIKE ? || '%')
 ORDER BY a.created_at DESC LIMIT ? OFFSET ?`

// ---------------------------------------------------------------- overview --

const TenantCounts = `SELECT status, count(*) AS n FROM platform.tenants GROUP BY status`
const OverviewCounts = `
SELECT (SELECT count(*) FROM platform.support_sessions WHERE ended_at IS NULL AND expires_at > now()) AS active_support,
       (SELECT count(*) FROM org.terminals WHERE status <> 'retired') AS terminals,
       (SELECT count(*) FROM iam.terminal_devices WHERE revoked_at IS NULL) AS paired_devices,
       (SELECT count(*) FROM iam.terminal_devices WHERE revoked_at IS NULL AND last_seen_at > now() - interval '24 hours') AS seen_24h`
