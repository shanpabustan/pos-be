// Package script: device pairing SQL. [PLATFORM] statements run on the
// BYPASSRLS pool (via PlatformTenantTx) and filter by tenant explicitly.
package script

// [TENANT] RLS + location scope: the caller must see the terminal.
const TerminalVisible = `SELECT t.id FROM org.terminals t
 WHERE t.tenant_id = app.current_tenant_id() AND t.id = ? AND t.status <> 'retired'`

// [PLATFORM] Only one open code per terminal.
const ExpireOpenCodes = `UPDATE iam.terminal_pairing_codes SET expires_at = now()
 WHERE tenant_id = ? AND terminal_id = ? AND used_at IS NULL AND expires_at > now()`

const InsertCode = `INSERT INTO iam.terminal_pairing_codes (tenant_id, terminal_id, code_hash, expires_at, created_by)
VALUES (?, ?, ?, ?, ?)`

// [PLATFORM]
const FindCode = `
SELECT c.tenant_id, c.id AS code_id, c.terminal_id, c.expires_at, c.used_at, c.created_by,
       t.status AS terminal_status, tn.status AS tenant_status
  FROM iam.terminal_pairing_codes c
  JOIN org.terminals t     ON t.tenant_id = c.tenant_id AND t.id = c.terminal_id
  JOIN platform.tenants tn ON tn.id = c.tenant_id
 WHERE c.code_hash = ?
   FOR UPDATE OF c`

const UseCode = `UPDATE iam.terminal_pairing_codes SET used_at = now() WHERE tenant_id = ? AND id = ?`

const RevokeLive = `UPDATE iam.terminal_devices SET revoked_at = now(), revoked_by = NULLIF(?, '')::uuid
 WHERE tenant_id = ? AND terminal_id = ? AND revoked_at IS NULL`

const InsertDevice = `
INSERT INTO iam.terminal_devices (tenant_id, terminal_id, name, key_prefix, key_hash, fingerprint, app_version, paired_by)
VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`

// Pairing activates a pending terminal and records the device facts.
const ActivateTerminal = `
UPDATE org.terminals
   SET status = CASE WHEN status = 'pending' THEN 'active' ELSE status END,
       device_fingerprint = COALESCE(?, device_fingerprint),
       app_version = COALESCE(?, app_version),
       last_seen_at = now()
 WHERE tenant_id = ? AND id = ?`

// [PLATFORM]
const DeviceContext = `
SELECT tn.id AS tenant_id, tn.slug::text AS tenant_slug, tn.name AS tenant_name, tn.status AS tenant_status,
       tn.base_currency,
       t.id AS terminal_id, t.code::text AS terminal_code, t.name AS terminal_name, t.status AS terminal_status,
       t.terminal_type,
       l.id AS location_id, l.code::text AS location_code, l.name AS location_name, l.timezone, l.currency_code,
       COALESCE((SELECT string_agg(x.code, ',' ORDER BY x.code)
                   FROM (SELECT f.module_code AS code FROM platform.tenant_features f
                          WHERE f.tenant_id = tn.id AND f.is_enabled
                         UNION
                         SELECT pm.code FROM platform.modules pm WHERE pm.is_core) x), '') AS modules
  FROM org.terminals t
  JOIN org.locations l     ON l.tenant_id = t.tenant_id AND l.id = t.location_id
  JOIN platform.tenants tn ON tn.id = t.tenant_id
 WHERE t.tenant_id = ? AND t.id = ?`

// [PLATFORM]
const FindDeviceKey = `
SELECT d.tenant_id, d.id AS device_id, d.terminal_id, d.key_hash, d.revoked_at
  FROM iam.terminal_devices d
 WHERE d.key_prefix = ?`

// [PLATFORM] Throttled heartbeat.
const TouchDevice = `
WITH d AS (
  UPDATE iam.terminal_devices SET last_seen_at = now()
   WHERE tenant_id = ? AND id = ? AND (last_seen_at IS NULL OR last_seen_at < now() - interval '1 minute')
  RETURNING tenant_id, terminal_id)
UPDATE org.terminals t SET last_seen_at = now()
  FROM d WHERE t.tenant_id = d.tenant_id AND t.id = d.terminal_id`

// [TENANT]
const ListDevices = `
SELECT id, terminal_id, name, key_prefix, fingerprint, app_version, paired_at, last_seen_at, revoked_at
  FROM iam.terminal_devices
 WHERE tenant_id = app.current_tenant_id() AND terminal_id = ?
 ORDER BY paired_at DESC`

// [TENANT] RLS restricts to the tenant; the terminal join applies location scope.
const RevokeDevice = `
UPDATE iam.terminal_devices d SET revoked_at = now(), revoked_by = app.current_user_id()
  FROM org.terminals t
 WHERE d.tenant_id = app.current_tenant_id() AND d.id = ? AND d.revoked_at IS NULL
   AND t.tenant_id = d.tenant_id AND t.id = d.terminal_id
RETURNING d.key_prefix`

// ------------------------------------------------------------ device login --

// [PLATFORM] app.tenant_id is set (PlatformTenantTx) so accessible_location_ids works.
const memberSelect = `
SELECT m.id AS membership_id, m.user_id, u.display_name, u.password_hash,
       pc.pin_hash, COALESCE(pc.failed_attempts, 0) AS failed_attempts, pc.locked_until,
       (SELECT a IS NULL OR ?::uuid = ANY (a) FROM iam.accessible_location_ids(m.id) a) AS can_access
  FROM iam.tenant_memberships m
  JOIN iam.users u ON u.id = m.user_id
  JOIN platform.tenants tn ON tn.id = m.tenant_id
  LEFT JOIN iam.pos_credentials pc ON pc.tenant_id = m.tenant_id AND pc.membership_id = m.id
 WHERE m.tenant_id = ? AND m.status = 'active' AND u.status = 'active'
   AND NOT m.is_platform_support AND tn.status IN ('trial', 'active')`

const MemberByEmail = memberSelect + ` AND u.email = ?::citext`

const MemberByEmployeeCode = memberSelect + ` AND m.employee_code = ?::citext`

const PINFailed = `
UPDATE iam.pos_credentials
   SET failed_attempts = failed_attempts + 1,
       locked_until = CASE WHEN failed_attempts + 1 >= ? THEN now() + make_interval(mins => ?) ELSE locked_until END
 WHERE tenant_id = ? AND membership_id = ?`

const PINOK = `UPDATE iam.pos_credentials SET failed_attempts = 0, locked_until = NULL
 WHERE tenant_id = ? AND membership_id = ? AND (failed_attempts > 0 OR locked_until IS NOT NULL)`

// [TENANT]
const UpsertPIN = `
INSERT INTO iam.pos_credentials (tenant_id, membership_id, pin_hash)
SELECT m.tenant_id, m.id, ? FROM iam.tenant_memberships m
 WHERE m.tenant_id = app.current_tenant_id() AND m.id = ? AND m.employee_code IS NOT NULL
ON CONFLICT (tenant_id, membership_id)
DO UPDATE SET pin_hash = EXCLUDED.pin_hash, failed_attempts = 0, locked_until = NULL, rotated_at = now()
RETURNING membership_id AS id`

const DeletePIN = `DELETE FROM iam.pos_credentials WHERE tenant_id = app.current_tenant_id() AND membership_id = ?`

// ------------------------------------------------------------- offline mode --

// [PLATFORM] (app.tenant_id set) staff who may sign in offline at the site.
const OfflineRoster = `SELECT * FROM iam.offline_roster(?)`

const OfflineSettings = `
SELECT COALESCE((SELECT (value #>> '{}')::int FROM platform.tenant_settings
                  WHERE tenant_id = ? AND key = 'pos.offline_max_hours'), 72) AS max_hours,
       COALESCE((SELECT (value #>> '{}')::boolean FROM platform.tenant_settings
                  WHERE tenant_id = ? AND key = 'pos.offline_pin_login'), true) AS pin_login`

// [TENANT] cashiers named by offline sales must be real (non-support) members.
const ValidCashiers = `SELECT id FROM iam.tenant_memberships
 WHERE tenant_id = app.current_tenant_id() AND id = ANY (?::uuid[]) AND NOT is_platform_support`

const SyncBatch = `
SELECT id, terminal_id, batch_id, received_at, item_count, accepted, duplicates, rejected, errors, results
  FROM sales.sync_batch(?, ?, ?::jsonb)`
