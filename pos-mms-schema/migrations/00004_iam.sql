-- +goose Up
-- =============================================================================
-- 00004 IAM — global identities, tenant memberships, RBAC scoped to org nodes,
--             POS PIN credentials, API clients/keys for integrations
-- =============================================================================

-- Global identity: one person can belong to many tenants.
-- No RLS (looked up before a tenant is known). The API role only gets
-- column-level access; credentials are readable by app_platform (auth service).
CREATE TABLE iam.users (
  id             uuid         PRIMARY KEY DEFAULT uuidv7(),
  email          citext       UNIQUE,
  phone          text         UNIQUE,
  display_name   text         NOT NULL,
  password_hash  text,                                       -- NULL for SSO-only users
  mfa_enabled    boolean      NOT NULL DEFAULT false,
  locale         text,
  status         text         NOT NULL DEFAULT 'active'
                 CHECK (status IN ('invited','active','locked','disabled')),
  last_login_at  timestamptz,
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer      NOT NULL DEFAULT 1,
  CHECK (email IS NOT NULL OR phone IS NOT NULL)
);
CREATE TRIGGER trg_touch_row BEFORE UPDATE ON iam.users
  FOR EACH ROW EXECUTE FUNCTION app.tg_touch_row();
GRANT SELECT (id, email, phone, display_name, locale, status) ON iam.users TO app_user, app_readonly;
GRANT SELECT, INSERT, UPDATE ON iam.users TO app_platform;

-- Global permission catalogue, owned by the platform (code-defined).
CREATE TABLE iam.permissions (
  code         text  PRIMARY KEY CHECK (code ~ '^[a-z_]+(\.[a-z_]+)+$'),  -- 'sales.void'
  module_code  text  NOT NULL REFERENCES platform.modules (code),
  description  text  NOT NULL
);
GRANT SELECT ON iam.permissions TO app_user, app_readonly;
GRANT SELECT, INSERT, UPDATE, DELETE ON iam.permissions TO app_platform;

CREATE TABLE iam.roles (
  tenant_id    uuid         NOT NULL REFERENCES platform.tenants (id),
  id           uuid         NOT NULL DEFAULT uuidv7(),
  code         citext       NOT NULL,
  name         text         NOT NULL,
  description  text,
  is_system    boolean      NOT NULL DEFAULT false,         -- seeded template roles, not deletable
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  change_seq   bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
SELECT app.register_table('iam.roles');

CREATE TABLE iam.role_permissions (
  tenant_id        uuid  NOT NULL,
  role_id          uuid  NOT NULL,
  permission_code  text  NOT NULL REFERENCES iam.permissions (code),
  created_at       timestamptz NOT NULL DEFAULT now(),
  created_by       uuid  DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, role_id, permission_code),
  FOREIGN KEY (tenant_id, role_id) REFERENCES iam.roles (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('iam.role_permissions');

CREATE TABLE iam.tenant_memberships (
  tenant_id            uuid         NOT NULL REFERENCES platform.tenants (id),
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  user_id              uuid         NOT NULL REFERENCES iam.users (id),
  employee_code        citext,
  default_location_id  uuid,
  status               text         NOT NULL DEFAULT 'active'
                       CHECK (status IN ('invited','active','suspended','left')),
  joined_at            timestamptz  NOT NULL DEFAULT now(),
  left_at              timestamptz,
  created_at           timestamptz  NOT NULL DEFAULT now(),
  updated_at           timestamptz  NOT NULL DEFAULT now(),
  created_by           uuid         DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer      NOT NULL DEFAULT 1,
  change_seq           bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, user_id),
  UNIQUE (tenant_id, employee_code),
  FOREIGN KEY (tenant_id, default_location_id) REFERENCES org.locations (tenant_id, id)
);
CREATE INDEX ix_tenant_memberships_user ON iam.tenant_memberships (user_id);
SELECT app.register_table('iam.tenant_memberships');

-- Role granted on an org subtree: "manager at Region NCR" covers every node
-- under Region NCR. This is the source for app.location_ids at request time.
CREATE TABLE iam.membership_roles (
  tenant_id      uuid         NOT NULL,
  id             uuid         NOT NULL DEFAULT uuidv7(),
  membership_id  uuid         NOT NULL,
  role_id        uuid         NOT NULL,
  org_unit_id    uuid         NOT NULL,                     -- scope root (subtree)
  valid_from     timestamptz  NOT NULL DEFAULT now(),
  valid_to       timestamptz,
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer      NOT NULL DEFAULT 1,
  change_seq     bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, membership_id, role_id, org_unit_id),
  FOREIGN KEY (tenant_id, membership_id) REFERENCES iam.tenant_memberships (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, role_id)       REFERENCES iam.roles (tenant_id, id),
  FOREIGN KEY (tenant_id, org_unit_id)   REFERENCES org.org_units (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_to > valid_from)
);
CREATE INDEX ix_membership_roles_org_unit ON iam.membership_roles (tenant_id, org_unit_id);
SELECT app.register_table('iam.membership_roles');

-- Quick POS login. Synced (hash only) to terminals for offline login.
CREATE TABLE iam.pos_credentials (
  tenant_id        uuid         NOT NULL,
  membership_id    uuid         NOT NULL,
  pin_hash         text         NOT NULL,                   -- argon2id / bcrypt
  failed_attempts  smallint     NOT NULL DEFAULT 0,
  locked_until     timestamptz,
  rotated_at       timestamptz  NOT NULL DEFAULT now(),
  created_at       timestamptz  NOT NULL DEFAULT now(),
  updated_at       timestamptz  NOT NULL DEFAULT now(),
  created_by       uuid         DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer      NOT NULL DEFAULT 1,
  change_seq       bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, membership_id),
  FOREIGN KEY (tenant_id, membership_id) REFERENCES iam.tenant_memberships (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('iam.pos_credentials');

-- Machine clients (ERP, e-commerce, accounting connectors, partner apps).
CREATE TABLE iam.api_clients (
  tenant_id     uuid         NOT NULL REFERENCES platform.tenants (id),
  id            uuid         NOT NULL DEFAULT uuidv7(),
  name          text         NOT NULL,
  org_unit_id   uuid         NOT NULL,                      -- data scope of the client
  scopes        text[]       NOT NULL DEFAULT '{}',          -- permission codes
  status        text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, org_unit_id) REFERENCES org.org_units (tenant_id, id)
);
SELECT app.register_table('iam.api_clients');

-- key_prefix is globally unique so the auth layer can find the key (and its
-- tenant) before tenant context exists; only a hash of the secret is stored.
CREATE TABLE iam.api_keys (
  tenant_id      uuid         NOT NULL,
  id             uuid         NOT NULL DEFAULT uuidv7(),
  api_client_id  uuid         NOT NULL,
  key_prefix     text         NOT NULL UNIQUE,               -- e.g. 'pk_live_8Hq2'
  key_hash       text         NOT NULL,                      -- sha256/argon2 of full key
  expires_at     timestamptz,
  revoked_at     timestamptz,
  last_used_at   timestamptz,
  created_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, api_client_id) REFERENCES iam.api_clients (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('iam.api_keys');

-- +goose StatementBegin
-- Locations a membership can access (union of all active role scopes).
-- The Go layer calls this once per request/session and sets app.location_ids;
-- returns NULL when a scope covers the tenant root (=> use '*').
CREATE FUNCTION iam.accessible_location_ids(p_membership_id uuid)
RETURNS uuid[] LANGUAGE sql STABLE AS $$
  WITH scopes AS (
    SELECT ou.path, ou.parent_id IS NULL AS is_root
      FROM iam.membership_roles mr
      JOIN org.org_units ou ON ou.tenant_id = mr.tenant_id AND ou.id = mr.org_unit_id
     WHERE mr.tenant_id = app.current_tenant_id()
       AND mr.membership_id = p_membership_id
       AND mr.valid_from <= now() AND (mr.valid_to IS NULL OR mr.valid_to > now()))
  SELECT CASE WHEN bool_or(s.is_root) THEN NULL
              ELSE (SELECT COALESCE(array_agg(DISTINCT l.id), '{}')
                      FROM org.locations l
                      JOIN org.org_units lu ON lu.tenant_id = l.tenant_id AND lu.id = l.org_unit_id
                      JOIN scopes s2 ON lu.path <@ s2.path
                     WHERE l.tenant_id = app.current_tenant_id())
         END
    FROM scopes s
$$;

-- Does the membership hold a permission at (or above) a given org node?
CREATE FUNCTION iam.has_permission(p_membership_id uuid, p_permission text, p_org_unit_id uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1
      FROM iam.membership_roles mr
      JOIN iam.role_permissions rp ON rp.tenant_id = mr.tenant_id AND rp.role_id = mr.role_id
      JOIN org.org_units scope ON scope.tenant_id = mr.tenant_id AND scope.id = mr.org_unit_id
      JOIN org.org_units target ON target.tenant_id = mr.tenant_id AND target.id = p_org_unit_id
     WHERE mr.tenant_id = app.current_tenant_id()
       AND mr.membership_id = p_membership_id
       AND rp.permission_code = p_permission
       AND scope.path @> target.path
       AND mr.valid_from <= now() AND (mr.valid_to IS NULL OR mr.valid_to > now()))
$$;
-- +goose StatementEnd

-- Seed core permissions (extend per module as phases land).
INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('org.manage',            'retail_core', 'Manage org units, locations, terminals'),
  ('org.policy_manage',     'franchise',   'Manage inheritance policies'),
  ('iam.manage',            'retail_core', 'Manage users, roles and API clients'),
  ('catalog.view',          'retail_core', 'View catalog'),
  ('catalog.manage',        'retail_core', 'Create/edit products'),
  ('pricing.manage',        'retail_core', 'Manage price lists'),
  ('pricing.promo_manage',  'retail_core', 'Manage promotions'),
  ('sales.sell',            'retail_core', 'Ring up sales'),
  ('sales.discount_manual', 'retail_core', 'Apply manual discounts'),
  ('sales.void',            'retail_core', 'Void a sale'),
  ('sales.refund',          'retail_core', 'Process refunds'),
  ('sales.price_override',  'retail_core', 'Override item price'),
  ('cash.open_close',       'retail_core', 'Open / close cash sessions'),
  ('cash.pay_in_out',       'retail_core', 'Cash pay-in / pay-out'),
  ('inventory.view',        'retail_core', 'View stock'),
  ('inventory.adjust',      'retail_core', 'Post stock adjustments'),
  ('inventory.transfer',    'retail_core', 'Create / receive transfers'),
  ('inventory.count',       'retail_core', 'Perform stock counts'),
  ('purchasing.manage',     'retail_core', 'Create purchase orders'),
  ('purchasing.approve',    'retail_core', 'Approve purchase orders'),
  ('reports.view',          'retail_core', 'View reports');

-- +goose Down
DROP FUNCTION IF EXISTS iam.has_permission(uuid, text, uuid), iam.accessible_location_ids(uuid);
DROP TABLE IF EXISTS iam.api_keys, iam.api_clients, iam.pos_credentials, iam.membership_roles,
  iam.tenant_memberships, iam.role_permissions, iam.roles, iam.permissions, iam.users CASCADE;
