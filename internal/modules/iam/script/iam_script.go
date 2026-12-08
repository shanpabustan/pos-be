// Package script: IAM SQL (tenant transaction / RLS). iam.users is global;
// app_user may read only id, email, phone, display_name, locale, status.
package script

const ListPermissions = `
SELECT code, module_code, description FROM iam.permissions ORDER BY code`

const roleSelect = `
SELECT r.id, r.code::text AS code, r.name, r.description, r.is_system, r.version,
       COALESCE(array_agg(rp.permission_code ORDER BY rp.permission_code)
                  FILTER (WHERE rp.permission_code IS NOT NULL), '{}') AS permissions
  FROM iam.roles r
  LEFT JOIN iam.role_permissions rp ON rp.tenant_id = r.tenant_id AND rp.role_id = r.id
 WHERE r.tenant_id = app.current_tenant_id()`

const ListRoles = roleSelect + `
 GROUP BY r.tenant_id, r.id ORDER BY r.name`

const GetRole = roleSelect + ` AND r.id = ?
 GROUP BY r.tenant_id, r.id`

const InsertRole = `
INSERT INTO iam.roles (tenant_id, code, name, description)
VALUES (app.current_tenant_id(), ?, ?, ?)
RETURNING id`

const UpdateRole = `
UPDATE iam.roles
   SET name = COALESCE(?, name), description = COALESCE(?, description)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING id`

const RoleExists = `SELECT EXISTS (SELECT 1 FROM iam.roles WHERE tenant_id = app.current_tenant_id() AND id = ?)`

const DeleteRolePermissions = `
DELETE FROM iam.role_permissions WHERE tenant_id = app.current_tenant_id() AND role_id = ?`

// Unknown codes fail the FK to iam.permissions (=> 422).
const InsertRolePermissions = `
INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
SELECT app.current_tenant_id(), ?, p FROM unnest(?::text[]) AS p
ON CONFLICT DO NOTHING`

// Privilege-escalation guard: permissions of a role that the grantor does
// NOT hold at the target node.
const RolePermissionsNotHeld = `
SELECT rp.permission_code
  FROM iam.role_permissions rp
 WHERE rp.tenant_id = app.current_tenant_id() AND rp.role_id = ?
   AND NOT iam.has_permission(?::uuid, rp.permission_code, ?::uuid)`

// Same guard for a raw permission list (role editing).
const PermissionsNotHeldAnywhere = `
SELECT p
  FROM unnest(?::text[]) AS p
 WHERE NOT EXISTS (
   SELECT 1 FROM iam.membership_roles mr
     JOIN iam.role_permissions rp ON rp.tenant_id = mr.tenant_id AND rp.role_id = mr.role_id
    WHERE mr.tenant_id = app.current_tenant_id() AND mr.membership_id = ?
      AND rp.permission_code = p
      AND mr.valid_from <= now() AND (mr.valid_to IS NULL OR mr.valid_to > now()))`

// ------------------------------------------------------------- memberships --

const membershipCols = `
SELECT m.id, m.user_id, u.display_name, u.email::text AS email, m.employee_code::text AS employee_code,
       m.status, m.default_location_id, m.joined_at, m.version, m.is_platform_support,
       EXISTS (SELECT 1 FROM iam.pos_credentials pc
                WHERE pc.tenant_id = m.tenant_id AND pc.membership_id = m.id) AS has_pin
  FROM iam.tenant_memberships m
  JOIN iam.users u ON u.id = m.user_id`

const ListMemberships = membershipCols + `
 WHERE m.tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR m.status = ?)
   AND (?::text IS NULL OR u.display_name ILIKE '%' || ? || '%'
                        OR u.email::text ILIKE '%' || ? || '%'
                        OR m.employee_code::text ILIKE '%' || ? || '%')
 ORDER BY u.display_name
 LIMIT ? OFFSET ?`

const GetMembership = membershipCols + `
 WHERE m.tenant_id = app.current_tenant_id() AND m.id = ?`

const UpdateMembership = `
UPDATE iam.tenant_memberships
   SET employee_code       = COALESCE(?, employee_code),
       status              = COALESCE(?, status),
       default_location_id = COALESCE(?, default_location_id),
       left_at             = CASE WHEN ? = 'left' THEN now() ELSE left_at END
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING id`

const MembershipExists = `SELECT EXISTS (SELECT 1 FROM iam.tenant_memberships WHERE tenant_id = app.current_tenant_id() AND id = ?)`

// --------------------------------------------------------- role assignments --

const assignmentSelect = `
SELECT mr.id, mr.membership_id, mr.role_id, r.code::text AS role_code, r.name AS role_name,
       mr.org_unit_id, ou.code::text AS org_unit_code, ou.name AS org_unit_name,
       mr.valid_from, mr.valid_to
  FROM iam.membership_roles mr
  JOIN iam.roles r       ON r.tenant_id = mr.tenant_id AND r.id = mr.role_id
  JOIN org.org_units ou  ON ou.tenant_id = mr.tenant_id AND ou.id = mr.org_unit_id
 WHERE mr.tenant_id = app.current_tenant_id()`

const ListAssignments = assignmentSelect + ` AND mr.membership_id = ?
 ORDER BY ou.path, r.name`

const GetAssignment = assignmentSelect + ` AND mr.id = ? AND mr.membership_id = ?`

const InsertAssignment = `
INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id, valid_to)
VALUES (app.current_tenant_id(), ?, ?, ?, ?)
RETURNING id`

const DeleteAssignment = `
DELETE FROM iam.membership_roles
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND membership_id = ?`

// [PLATFORM] (PlatformTenantTx) creating global users needs the platform pool.
const FindUserIDByEmail = `SELECT id FROM iam.users WHERE email = ?::citext`

const InsertUser = `INSERT INTO iam.users (email, display_name, password_hash, status)
VALUES (?::citext, ?, ?, 'active') RETURNING id`

const InsertMembership = `INSERT INTO iam.tenant_memberships (tenant_id, user_id, employee_code, default_location_id)
VALUES (?, ?, ?, ?) RETURNING id`

const InsertMembershipRole = `INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id, valid_to)
SELECT ?, ?, r.id, ou.id, ?
  FROM iam.roles r, org.org_units ou
 WHERE r.tenant_id = ? AND r.id = ? AND ou.tenant_id = ? AND ou.id = ? AND r.code <> 'platform_support'
RETURNING id`

// [TENANT] the default location must be visible to the caller.
const LocationVisible = `SELECT id FROM org.locations WHERE tenant_id = app.current_tenant_id() AND id = ?`
