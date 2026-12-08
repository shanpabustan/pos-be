-- +goose Up
-- =============================================================================
-- 00002 REFERENCE + PLATFORM
-- Global reference data (no tenant_id, no RLS, read-only to the app) and the
-- tenant registry / subscription / feature-module layer.
-- =============================================================================

-- ---------------------------------------------------------------- reference --
CREATE TABLE ref.currencies (
  code         char(3)      PRIMARY KEY,                 -- ISO 4217
  name         text         NOT NULL,
  symbol       text,
  minor_units  smallint     NOT NULL DEFAULT 2 CHECK (minor_units BETWEEN 0 AND 4),
  is_active    boolean      NOT NULL DEFAULT true
);

CREATE TABLE ref.countries (
  code              char(2)  PRIMARY KEY,                -- ISO 3166-1 alpha-2
  name              text     NOT NULL,
  default_currency  char(3)  REFERENCES ref.currencies (code),
  default_timezone  text     NOT NULL,                   -- IANA, e.g. Asia/Manila
  default_locale    text     NOT NULL DEFAULT 'en'
);

-- ----------------------------------------------------------------- platform --
-- Feature modules the platform can switch on per tenant ("dynamic industry").
CREATE TABLE platform.modules (
  code         text     PRIMARY KEY,                     -- retail_core, fnb, lot_tracking ...
  name         text     NOT NULL,
  description  text,
  depends_on   text[]   NOT NULL DEFAULT '{}',
  is_core      boolean  NOT NULL DEFAULT false
);

CREATE TABLE platform.plans (
  id           uuid         PRIMARY KEY DEFAULT uuidv7(),
  code         citext       NOT NULL UNIQUE,
  name         text         NOT NULL,
  limits       jsonb        NOT NULL DEFAULT '{}',       -- {"max_locations":5,"max_terminals":10}
  included_modules text[]   NOT NULL DEFAULT '{}',
  is_active    boolean      NOT NULL DEFAULT true,
  created_at   timestamptz  NOT NULL DEFAULT now()
);

CREATE TABLE platform.tenants (
  id                uuid         PRIMARY KEY DEFAULT uuidv7(),
  slug              citext       NOT NULL UNIQUE,
  name              text         NOT NULL,
  status            text         NOT NULL DEFAULT 'trial'
                    CHECK (status IN ('trial','active','suspended','closed')),
  country_code      char(2)      NOT NULL REFERENCES ref.countries (code),
  base_currency     char(3)      NOT NULL REFERENCES ref.currencies (code),
  default_timezone  text         NOT NULL,
  default_locale    text         NOT NULL DEFAULT 'en',
  -- Silo/shard routing: which cluster this tenant's data lives on.
  db_cluster        text         NOT NULL DEFAULT 'shared-01',
  data_region       text         NOT NULL DEFAULT 'ap-southeast-1',
  created_at        timestamptz  NOT NULL DEFAULT now(),
  updated_at        timestamptz  NOT NULL DEFAULT now(),
  created_by        uuid         DEFAULT app.current_user_id(),
  updated_by        uuid,
  version           integer      NOT NULL DEFAULT 1,
  closed_at         timestamptz
);
-- Tenants table is keyed by id (it IS the tenant), so a custom policy.
ALTER TABLE platform.tenants ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_self ON platform.tenants
  USING (id = app.current_tenant_id());
GRANT SELECT, UPDATE ON platform.tenants TO app_user;
GRANT SELECT ON platform.tenants TO app_readonly;
GRANT SELECT, INSERT, UPDATE ON platform.tenants TO app_platform;
CREATE TRIGGER trg_touch_row BEFORE UPDATE ON platform.tenants
  FOR EACH ROW EXECUTE FUNCTION app.tg_touch_row();

CREATE TABLE platform.tenant_subscriptions (
  tenant_id            uuid         NOT NULL REFERENCES platform.tenants (id),
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  plan_id              uuid         NOT NULL REFERENCES platform.plans (id),
  status               text         NOT NULL DEFAULT 'active'
                       CHECK (status IN ('trialing','active','past_due','cancelled','expired')),
  current_period_start timestamptz  NOT NULL,
  current_period_end   timestamptz  NOT NULL,
  external_billing_id  text,                              -- Stripe/Xendit/PayMongo id
  created_at           timestamptz  NOT NULL DEFAULT now(),
  updated_at           timestamptz  NOT NULL DEFAULT now(),
  created_by           uuid         DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  CHECK (current_period_end > current_period_start)
);
-- Only one live subscription per tenant.
CREATE UNIQUE INDEX uq_tenant_subscriptions_live
  ON platform.tenant_subscriptions (tenant_id)
  WHERE status IN ('trialing','active','past_due');
SELECT app.register_table('platform.tenant_subscriptions');

CREATE TABLE platform.tenant_features (
  tenant_id    uuid         NOT NULL REFERENCES platform.tenants (id),
  module_code  text         NOT NULL REFERENCES platform.modules (code),
  is_enabled   boolean      NOT NULL DEFAULT true,
  config       jsonb        NOT NULL DEFAULT '{}',
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, module_code)
);
SELECT app.register_table('platform.tenant_features');

-- Typed-in-app key/value settings, e.g.
--   inventory.allow_negative_stock = true
--   pos.offline_max_hours          = 72
--   pos.receipt_block_size         = 500
CREATE TABLE platform.tenant_settings (
  tenant_id    uuid         NOT NULL REFERENCES platform.tenants (id),
  key          text         NOT NULL CHECK (key ~ '^[a-z0-9_]+(\.[a-z0-9_]+)+$'),
  value        jsonb        NOT NULL,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, key)
);
SELECT app.register_table('platform.tenant_settings');

-- Global tables: readable by the app, writable only by platform/migrations.
GRANT SELECT ON ref.currencies, ref.countries, platform.modules, platform.plans
  TO app_user, app_readonly;
GRANT SELECT, INSERT, UPDATE ON ref.currencies, ref.countries, platform.modules, platform.plans
  TO app_platform;

-- Seed reference data that the schema itself depends on.
INSERT INTO ref.currencies (code, name, symbol, minor_units) VALUES
  ('PHP','Philippine Peso','₱',2), ('USD','US Dollar','$',2),
  ('SGD','Singapore Dollar','S$',2), ('IDR','Indonesian Rupiah','Rp',2),
  ('MYR','Malaysian Ringgit','RM',2), ('THB','Thai Baht','฿',2),
  ('VND','Vietnamese Dong','₫',0), ('JPY','Japanese Yen','¥',0),
  ('EUR','Euro','€',2), ('AUD','Australian Dollar','A$',2);

INSERT INTO ref.countries (code, name, default_currency, default_timezone) VALUES
  ('PH','Philippines','PHP','Asia/Manila'), ('SG','Singapore','SGD','Asia/Singapore'),
  ('ID','Indonesia','IDR','Asia/Jakarta'),  ('MY','Malaysia','MYR','Asia/Kuala_Lumpur'),
  ('TH','Thailand','THB','Asia/Bangkok'),   ('VN','Vietnam','VND','Asia/Ho_Chi_Minh'),
  ('US','United States','USD','America/New_York'), ('AU','Australia','AUD','Australia/Sydney');

INSERT INTO platform.modules (code, name, depends_on, is_core) VALUES
  ('retail_core',    'Retail POS + merchandise core', '{}', true),
  ('multi_currency', 'Multi-currency tenders and price lists', '{retail_core}', false),
  ('lot_tracking',   'Lot / expiry tracking (FEFO)', '{retail_core}', false),
  ('serial_tracking','Serial number tracking', '{retail_core}', false),
  ('fnb',            'Food & beverage: modifiers, recipes, tables, kitchen', '{retail_core}', false),
  ('franchise',      'Franchise hierarchy, policies, inter-company', '{retail_core}', false),
  ('loyalty',        'Customer loyalty points', '{retail_core}', false),
  ('fiscal_ph_bir',  'Philippines BIR POS compliance', '{retail_core}', false);

-- +goose Down
DROP TABLE IF EXISTS platform.tenant_settings, platform.tenant_features,
  platform.tenant_subscriptions, platform.tenants, platform.plans, platform.modules,
  ref.countries, ref.currencies CASCADE;
