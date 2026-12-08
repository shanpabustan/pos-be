-- +goose Up
-- =============================================================================
-- Phase 8: platform console (super admin), tenant provisioning, support
-- sessions, POS device pairing and PIN login.
--
--   platform.platform_admins   who may use /api/v1/platform (super_admin | support | billing)
--   platform.admin_audit       append-only log of every console action
--   platform.support_sessions  time-boxed "act as tenant" access (tenant can see them)
--   iam.terminal_pairing_codes one-time codes that bind a POS device to a terminal
--   iam.terminal_devices       paired devices; the device key is stored hashed
--
-- Functions run on the app_platform pool (BYPASSRLS) with app.tenant_id set, so
-- defaults, triggers and audit columns behave exactly as on the app_user pool:
--   platform.provision_tenant(jsonb)            -> jsonb
--   platform.open_support_session(...)          -> session row
--   platform.end_support_session(uuid)
--   org.ensure_terminal_sequences(uuid)          (also called by the org module)
-- =============================================================================

-- Provisioning and support sessions write tenant rows on the platform pool,
-- which fires tg_bump_change_seq.
GRANT USAGE ON SEQUENCE app.change_seq TO app_platform;

-- ------------------------------------------------------------- admins --
CREATE TABLE platform.platform_admins (
  user_id     uuid         PRIMARY KEY REFERENCES iam.users (id),
  role        text         NOT NULL CHECK (role IN ('super_admin','support','billing')),
  status      text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
  created_at  timestamptz  NOT NULL DEFAULT now(),
  updated_at  timestamptz  NOT NULL DEFAULT now(),
  created_by  uuid         DEFAULT app.current_user_id(),
  updated_by  uuid,
  version     integer      NOT NULL DEFAULT 1
);
CREATE TRIGGER trg_touch_row BEFORE UPDATE ON platform.platform_admins
  FOR EACH ROW EXECUTE FUNCTION app.tg_touch_row();
GRANT SELECT, INSERT, UPDATE ON platform.platform_admins TO app_platform;

CREATE TABLE platform.admin_audit (
  id             uuid         PRIMARY KEY DEFAULT uuidv7(),
  admin_user_id  uuid         NOT NULL REFERENCES iam.users (id),
  action         text         NOT NULL,                 -- 'tenant.provision', 'support.open' ...
  -- the tenant acted on (not an owner: this is a platform table, never RLS-scoped)
  subject_tenant_id uuid      REFERENCES platform.tenants (id),
  target_type    text,
  target_id      uuid,
  details        jsonb        NOT NULL DEFAULT '{}',
  request_id     text,
  client_ip      text,
  created_at     timestamptz  NOT NULL DEFAULT now()
);
CREATE INDEX ix_admin_audit_tenant ON platform.admin_audit (subject_tenant_id, created_at DESC);
CREATE INDEX ix_admin_audit_admin  ON platform.admin_audit (admin_user_id, created_at DESC);
GRANT SELECT, INSERT ON platform.admin_audit TO app_platform;   -- append-only

-- Support access is visible to the tenant (RLS: own rows only).
CREATE TABLE platform.support_sessions (
  tenant_id      uuid         NOT NULL REFERENCES platform.tenants (id),
  id             uuid         NOT NULL DEFAULT uuidv7(),
  admin_user_id  uuid         NOT NULL REFERENCES iam.users (id),
  membership_id  uuid         NOT NULL,
  reason         text         NOT NULL CHECK (length(reason) BETWEEN 3 AND 500),
  started_at     timestamptz  NOT NULL DEFAULT now(),
  expires_at     timestamptz  NOT NULL,
  ended_at       timestamptz,
  PRIMARY KEY (tenant_id, id),
  CHECK (expires_at > started_at),
  FOREIGN KEY (tenant_id, membership_id) REFERENCES iam.tenant_memberships (tenant_id, id)
);
CREATE INDEX ix_support_sessions_tenant ON platform.support_sessions (tenant_id, started_at DESC);
ALTER TABLE platform.support_sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON platform.support_sessions USING (tenant_id = app.current_tenant_id());
GRANT SELECT ON platform.support_sessions TO app_user, app_readonly;
GRANT SELECT, INSERT, UPDATE ON platform.support_sessions TO app_platform;

-- Support memberships are real memberships (RLS, permissions, audit all work
-- unchanged) but are flagged: never listed at login, never refreshable.
ALTER TABLE iam.tenant_memberships
  ADD COLUMN is_platform_support boolean NOT NULL DEFAULT false;

-- ------------------------------------------------------- device pairing --
CREATE TABLE iam.terminal_pairing_codes (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  terminal_id  uuid         NOT NULL,
  code_hash    text         NOT NULL UNIQUE,              -- sha256(code); global lookup before tenant is known
  expires_at   timestamptz  NOT NULL,
  used_at      timestamptz,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('iam.terminal_pairing_codes');

CREATE TABLE iam.terminal_devices (
  tenant_id     uuid         NOT NULL,
  id            uuid         NOT NULL DEFAULT uuidv7(),
  terminal_id   uuid         NOT NULL,
  name          text         NOT NULL,
  key_prefix    text         NOT NULL UNIQUE,
  key_hash      text         NOT NULL,
  fingerprint   text,
  app_version   text,
  paired_at     timestamptz  NOT NULL DEFAULT now(),
  paired_by     uuid,                                     -- user who issued the pairing code
  revoked_at    timestamptz,
  revoked_by    uuid,
  last_seen_at  timestamptz,
  created_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id)
);
-- One live device per terminal (fiscal: one machine per terminal).
CREATE UNIQUE INDEX uq_terminal_devices_live ON iam.terminal_devices (tenant_id, terminal_id) WHERE revoked_at IS NULL;
SELECT app.register_table('iam.terminal_devices');

-- POS PIN credentials are read/written by the device login on the platform
-- pool (the device knows its tenant from its key).

-- -------------------------------------------------------- numbering --
-- +goose StatementBegin
-- Sales invoice + return numbering for a terminal (idempotent). The org
-- module calls it when a terminal is created; provisioning calls it too.
CREATE FUNCTION org.ensure_terminal_sequences(p_terminal_id uuid)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  v_loc  text;
  v_term text;
  v_tz   text;
BEGIN
  SELECT upper(l.code::text), upper(t.code::text), l.timezone INTO v_loc, v_term, v_tz
    FROM org.terminals t JOIN org.locations l ON l.tenant_id = t.tenant_id AND l.id = t.location_id
   WHERE t.tenant_id = app.current_tenant_id() AND t.id = p_terminal_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'terminal % not found', p_terminal_id; END IF;

  INSERT INTO org.document_sequences (tenant_id, scope_type, scope_id, doc_type, prefix, padding, reset_policy, timezone)
  VALUES (app.current_tenant_id(), 'terminal', p_terminal_id, 'sales_invoice', 'SI-' || v_loc || '-' || v_term || '-', 8, 'never', v_tz),
         (app.current_tenant_id(), 'terminal', p_terminal_id, 'sales_return',  'RT-' || v_loc || '-' || v_term || '-', 8, 'never', v_tz)
  ON CONFLICT ON CONSTRAINT uq_document_sequences_scope DO NOTHING;
END $$;
-- +goose StatementEnd

-- ------------------------------------------------------ provisioning --
-- +goose StatementBegin
-- Creates a working tenant in one transaction. Input (jsonb):
--   slug, name, country_code                     required
--   status ('trial'|'active'), base_currency, timezone, locale
--   plan_code, modules[]                         features = plan.included_modules ∪ modules
--   vat_rate                                     default per country (review per market)
--   owner { email, display_name, password_hash } user is created when the email is new
--   legal_entity { registered_name, tax_id, is_vat_registered }
--   location { code, name, location_type }       optional first store
--   terminal { code, name }                      optional, needs location
-- Returns ids of everything created. Must run as app_platform.
CREATE FUNCTION platform.provision_tenant(p jsonb)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  v_country   ref.countries;
  v_tenant    uuid := uuidv7();
  v_slug      text := lower(trim(p ->> 'slug'));
  v_code      text;
  v_currency  text;
  v_tz        text;
  v_plan      platform.plans;
  v_modules   text[];
  v_bad       text;
  v_owner     jsonb := p -> 'owner';
  v_user      uuid;
  v_user_new  boolean := false;
  v_root      uuid := uuidv7();
  v_le_unit   uuid := uuidv7();
  v_le        uuid := uuidv7();
  v_juris     uuid := uuidv7();
  v_tax_std   uuid := uuidv7();
  v_tax_ex    uuid := uuidv7();
  v_fiscal    uuid;
  v_vat       numeric;
  v_role_own  uuid;
  v_member    uuid := uuidv7();
  v_pl        uuid := uuidv7();
  v_loc_unit  uuid;
  v_loc       uuid;
  v_term      uuid;
BEGIN
  IF v_slug IS NULL OR v_slug !~ '^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$' THEN
    RAISE EXCEPTION 'slug must be 3-50 characters: lowercase letters, digits and hyphens';
  END IF;
  IF EXISTS (SELECT 1 FROM platform.tenants WHERE slug = v_slug::citext) THEN
    RAISE EXCEPTION 'slug "%" is already taken', v_slug;
  END IF;
  IF COALESCE(trim(p ->> 'name'), '') = '' THEN RAISE EXCEPTION 'name is required'; END IF;
  SELECT * INTO v_country FROM ref.countries WHERE code = upper(p ->> 'country_code');
  IF NOT FOUND THEN RAISE EXCEPTION 'unsupported country %', p ->> 'country_code'; END IF;
  IF v_owner IS NULL OR COALESCE(v_owner ->> 'email', '') = '' THEN RAISE EXCEPTION 'owner.email is required'; END IF;

  v_currency := COALESCE(upper(p ->> 'base_currency'), v_country.default_currency);
  v_tz       := COALESCE(p ->> 'timezone', v_country.default_timezone);
  v_code     := left(upper(replace(v_slug, '-', '_')), 30);

  -- plan + modules -------------------------------------------------------
  IF p ? 'plan_code' THEN
    SELECT * INTO v_plan FROM platform.plans WHERE code = (p ->> 'plan_code')::citext AND is_active;
    IF NOT FOUND THEN RAISE EXCEPTION 'unknown plan %', p ->> 'plan_code'; END IF;
  END IF;
  SELECT array_agg(DISTINCT m) INTO v_modules
    FROM unnest(COALESCE(v_plan.included_modules, '{}') ||
                COALESCE(ARRAY(SELECT jsonb_array_elements_text(p -> 'modules')), '{}')) m
   WHERE m <> 'retail_core';
  SELECT string_agg(m, ', ') INTO v_bad FROM unnest(v_modules) m
   WHERE NOT EXISTS (SELECT 1 FROM platform.modules WHERE code = m);
  IF v_bad IS NOT NULL THEN RAISE EXCEPTION 'unknown module(s): %', v_bad; END IF;

  -- tenant (platform level) ------------------------------------------------
  INSERT INTO platform.tenants (id, slug, name, status, country_code, base_currency, default_timezone, default_locale)
  VALUES (v_tenant, v_slug, trim(p ->> 'name'), COALESCE(p ->> 'status', 'trial'), v_country.code,
          v_currency, v_tz, COALESCE(p ->> 'locale', v_country.default_locale));

  -- From here on every default / trigger sees the new tenant.
  PERFORM set_config('app.tenant_id', v_tenant::text, true);
  PERFORM set_config('app.location_ids', '*', true);

  IF v_plan.id IS NOT NULL THEN
    INSERT INTO platform.tenant_subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end)
    VALUES (v_tenant, v_plan.id, CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial' THEN 'trialing' ELSE 'active' END,
            now(), now() + CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial' THEN interval '30 days' ELSE interval '1 month' END);
  END IF;
  INSERT INTO platform.tenant_features (tenant_id, module_code)
  SELECT v_tenant, m FROM unnest(v_modules) m;

  -- owner user (global) ------------------------------------------------------
  SELECT id INTO v_user FROM iam.users WHERE email = (v_owner ->> 'email')::citext;
  IF v_user IS NULL THEN
    INSERT INTO iam.users (email, display_name, password_hash, status)
    VALUES ((v_owner ->> 'email')::citext, COALESCE(v_owner ->> 'display_name', v_owner ->> 'email'),
            v_owner ->> 'password_hash', 'active')
    RETURNING id INTO v_user;
    v_user_new := true;
  END IF;

  -- org skeleton -----------------------------------------------------------
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name)
  VALUES (v_tenant, v_root, NULL, 'root', v_code, trim(p ->> 'name'));
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name, ownership_type)
  VALUES (v_tenant, v_le_unit, v_root, 'legal_entity', 'LE_MAIN',
          COALESCE(p #>> '{legal_entity,registered_name}', trim(p ->> 'name')), 'corporate');

  -- tax: one jurisdiction, standard + exempt categories ----------------------
  v_vat := COALESCE((p ->> 'vat_rate')::numeric,
                    CASE v_country.code WHEN 'PH' THEN 12 WHEN 'SG' THEN 9 WHEN 'ID' THEN 11 WHEN 'TH' THEN 7
                                        WHEN 'VN' THEN 10 WHEN 'AU' THEN 10 ELSE 0 END);
  INSERT INTO tax.jurisdictions (tenant_id, id, country_code, code, name)
  VALUES (v_tenant, v_juris, v_country.code, v_country.code, v_country.name);
  INSERT INTO tax.tax_categories (tenant_id, id, code, name) VALUES
    (v_tenant, v_tax_std, 'VATABLE', 'Standard rated'),
    (v_tenant, v_tax_ex,  'VAT_EXEMPT', 'Exempt');
  INSERT INTO tax.tax_rates (tenant_id, jurisdiction_id, tax_category_id, tax_code, name, rate, report_bucket, valid_from) VALUES
    (v_tenant, v_juris, v_tax_std, 'VAT', 'VAT ' || trim(to_char(v_vat, 'FM990.##')) || '%', v_vat, 'vatable', '2000-01-01'),
    (v_tenant, v_juris, v_tax_ex,  'VAT', 'VAT exempt', 0, 'vat_exempt', '2000-01-01');
  IF v_country.code = 'PH' THEN
    v_fiscal := uuidv7();
    INSERT INTO tax.fiscal_profiles (tenant_id, id, country_code, code, name, rules)
    VALUES (v_tenant, v_fiscal, 'PH', 'PH_BIR', 'Philippines BIR',
      '{"receipt_doc_type":"sales_invoice","receipt_reset":"never","requires_terminal_permit":true,
        "accumulated_grand_total":true,"x_reading":true,"z_reading":true,"void_requires_reason":true,
        "show_vat_breakdown":["vatable","vat_exempt","zero_rated","vat_amount"]}');
  END IF;

  INSERT INTO org.legal_entities (tenant_id, id, org_unit_id, registered_name, tax_id, is_vat_registered,
                                  country_code, functional_currency, fiscal_profile_id)
  VALUES (v_tenant, v_le, v_le_unit, COALESCE(p #>> '{legal_entity,registered_name}', trim(p ->> 'name')),
          p #>> '{legal_entity,tax_id}', COALESCE((p #>> '{legal_entity,is_vat_registered}')::boolean, v_vat > 0),
          v_country.code, v_currency, v_fiscal);

  -- roles ---------------------------------------------------------------------
  INSERT INTO iam.roles (tenant_id, code, name, is_system)
  VALUES (v_tenant, 'owner', 'Owner', true) RETURNING id INTO v_role_own;
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT v_tenant, v_role_own, code FROM iam.permissions;

  WITH r(code, name, perms) AS (VALUES
    ('manager', 'Store manager', ARRAY['sales.sell','sales.view','sales.void','sales.refund','sales.discount_manual',
       'sales.price_override','cash.open_close','cash.pay_in_out','fiscal.reading','catalog.view','crm.view','crm.manage',
       'inventory.view','inventory.adjust','inventory.transfer','inventory.count','purchasing.manage','purchasing.receive',
       'loyalty.manage','stored_value.manage','reports.view','fnb.serve','fnb.kitchen','fnb.manage']),
    ('cashier', 'Cashier', ARRAY['sales.sell','cash.open_close','catalog.view','crm.view']),
    ('server',  'Server',  ARRAY['fnb.serve','sales.sell','cash.open_close','catalog.view','crm.view']),
    ('kitchen', 'Kitchen', ARRAY['fnb.kitchen']),
    ('stock_clerk', 'Stock clerk', ARRAY['inventory.view','inventory.adjust','inventory.transfer','inventory.count',
       'purchasing.receive','catalog.view'])),
  ins AS (
    INSERT INTO iam.roles (tenant_id, code, name, is_system)
    SELECT v_tenant, r.code, r.name, true FROM r RETURNING id, code)
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT v_tenant, ins.id, perm
    FROM ins JOIN r ON r.code = ins.code::text, unnest(r.perms) perm
   WHERE EXISTS (SELECT 1 FROM iam.permissions WHERE code = perm);

  INSERT INTO iam.tenant_memberships (tenant_id, id, user_id, employee_code)
  VALUES (v_tenant, v_member, v_user, 'OWNER');
  INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id)
  VALUES (v_tenant, v_member, v_role_own, v_root);

  -- catalog / pricing / sales defaults ------------------------------------------
  INSERT INTO catalog.uoms (tenant_id, code, name, uom_class, decimals, class_factor) VALUES
    (v_tenant, 'PCS', 'Piece', 'count', 0, 1),
    (v_tenant, 'KG', 'Kilogram', 'weight', 3, 1000),
    (v_tenant, 'G', 'Gram', 'weight', 0, 1),
    (v_tenant, 'L', 'Litre', 'volume', 3, 1000),
    (v_tenant, 'ML', 'Millilitre', 'volume', 0, 1),
    (v_tenant, 'BOX', 'Box', 'count', 0, NULL);

  INSERT INTO pricing.price_lists (tenant_id, id, owner_org_unit_id, code, name, currency_code, prices_include_tax)
  VALUES (v_tenant, v_pl, v_root, 'RETAIL', 'Retail ' || v_currency, v_currency, true);
  INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel, priority)
  VALUES (v_tenant, v_pl, v_root, 'any', 0);

  IF v_country.code = 'PH' THEN
    INSERT INTO pricing.discount_types (tenant_id, owner_org_unit_id, code, name, calc_method, default_value, base,
                                        tax_effect, is_statutory, excludes_promotions, capture_fields, fiscal_profile_id) VALUES
      (v_tenant, v_root, 'SC',  'Senior Citizen', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
       '[{"key":"id_no","label":"OSCA ID","required":true},{"key":"name","label":"Name","required":true}]', v_fiscal),
      (v_tenant, v_root, 'PWD', 'Person with Disability', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
       '[{"key":"id_no","label":"PWD ID","required":true},{"key":"name","label":"Name","required":true}]', v_fiscal);
  END IF;

  INSERT INTO sales.tender_types (tenant_id, code, name, kind, currency_code, opens_drawer, allows_change,
                                  is_foreign_currency, requires_reference, sort_order) VALUES
    (v_tenant, 'CASH',   'Cash',         'cash',         v_currency, true,  true,  false, false, 1),
    (v_tenant, 'CARD',   'Card',         'card',         NULL,       false, false, false, true,  2),
    (v_tenant, 'EWALLET', CASE WHEN v_country.code = 'PH' THEN 'GCash / Maya' ELSE 'E-wallet' END,
                                         'ewallet',      v_currency, false, false, false, true,  3),
    (v_tenant, 'GIFT',   'Gift card',    'gift_card',    v_currency, false, false, false, false, 4),
    (v_tenant, 'CREDIT', 'Store credit', 'store_credit', v_currency, false, false, false, false, 5);

  INSERT INTO inventory.reason_codes (tenant_id, code, name, direction) VALUES
    (v_tenant, 'DAMAGED', 'Damaged', 'out'), (v_tenant, 'EXPIRED', 'Expired', 'out'),
    (v_tenant, 'THEFT', 'Shrinkage / theft', 'out'), (v_tenant, 'FOUND', 'Found stock', 'in'),
    (v_tenant, 'OPENING', 'Opening balance', 'in'), (v_tenant, 'CORRECTION', 'Correction', 'both');

  INSERT INTO org.document_sequences (tenant_id, scope_type, scope_id, doc_type, prefix, padding, reset_policy, timezone)
  SELECT v_tenant, 'tenant', NULL, d.doc_type, d.prefix, 6, d.reset, v_tz
    FROM (VALUES ('customer','CUST-','never'), ('stock_adjustment','ADJ-','never'), ('stock_transfer','TRF-','never'),
                 ('stock_count','CNT-','never'), ('goods_receipt','GRN-','never'), ('supplier_return','SRT-','never'),
                 ('purchase_order','PO-','yearly')) d(doc_type, prefix, reset);

  INSERT INTO platform.tenant_settings (tenant_id, key, value) VALUES
    (v_tenant, 'pos.receipt_block_size', '500'), (v_tenant, 'pos.offline_max_hours', '72');

  -- optional first store + terminal --------------------------------------------
  IF p ? 'location' THEN
    v_loc_unit := uuidv7(); v_loc := uuidv7();
    INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name)
    VALUES (v_tenant, v_loc_unit, v_le_unit, 'location', upper(p #>> '{location,code}'), p #>> '{location,name}');
    INSERT INTO org.locations (tenant_id, id, org_unit_id, code, name, location_type, timezone, currency_code, tax_jurisdiction_id)
    VALUES (v_tenant, v_loc, v_loc_unit, upper(p #>> '{location,code}'), p #>> '{location,name}',
            COALESCE(p #>> '{location,location_type}', 'store'), v_tz, v_currency, v_juris);
    UPDATE iam.tenant_memberships SET default_location_id = v_loc WHERE tenant_id = v_tenant AND id = v_member;

    IF p ? 'terminal' THEN
      INSERT INTO org.terminals (tenant_id, location_id, code, name)
      VALUES (v_tenant, v_loc, upper(COALESCE(p #>> '{terminal,code}', 'POS-01')), COALESCE(p #>> '{terminal,name}', 'Lane 1'))
      RETURNING id INTO v_term;
      PERFORM org.ensure_terminal_sequences(v_term);
    END IF;
  ELSIF p ? 'terminal' THEN
    RAISE EXCEPTION 'a terminal needs a location';
  END IF;

  RETURN jsonb_build_object(
    'tenant_id', v_tenant, 'slug', v_slug, 'org_root_id', v_root, 'legal_entity_id', v_le,
    'owner_user_id', v_user, 'owner_created', v_user_new, 'owner_membership_id', v_member,
    'price_list_id', v_pl, 'location_id', v_loc, 'terminal_id', v_term, 'modules', to_jsonb(COALESCE(v_modules, '{}')));
END $$;
-- +goose StatementEnd

-- ---------------------------------------------------- support sessions --
-- +goose StatementBegin
-- Grants p_admin a time-boxed, all-permission membership at the tenant root.
-- The access token the API issues for it expires with the session; the role
-- assignment's valid_to enforces the same limit in the database.
CREATE FUNCTION platform.open_support_session(p_tenant uuid, p_admin uuid, p_reason text, p_minutes integer)
RETURNS platform.support_sessions LANGUAGE plpgsql AS $$
DECLARE
  v_member   iam.tenant_memberships;
  v_role     uuid;
  v_root     uuid;
  v_expires  timestamptz := now() + make_interval(mins => p_minutes);
  v_session  platform.support_sessions;
BEGIN
  IF p_minutes NOT BETWEEN 5 AND 480 THEN RAISE EXCEPTION 'session length must be 5-480 minutes'; END IF;
  PERFORM 1 FROM platform.tenants WHERE id = p_tenant AND status <> 'closed';
  IF NOT FOUND THEN RAISE EXCEPTION 'tenant not found or closed'; END IF;
  PERFORM set_config('app.tenant_id', p_tenant::text, true);
  PERFORM set_config('app.user_id', p_admin::text, true);

  SELECT id INTO v_root FROM org.org_units WHERE tenant_id = p_tenant AND parent_id IS NULL;
  IF v_root IS NULL THEN RAISE EXCEPTION 'tenant has no org root'; END IF;

  -- the support role follows the permission catalogue every time
  SELECT id INTO v_role FROM iam.roles WHERE tenant_id = p_tenant AND code = 'platform_support';
  IF v_role IS NULL THEN
    INSERT INTO iam.roles (tenant_id, code, name, is_system)
    VALUES (p_tenant, 'platform_support', 'Platform support (time-boxed)', true) RETURNING id INTO v_role;
  END IF;
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT p_tenant, v_role, code FROM iam.permissions
  ON CONFLICT DO NOTHING;

  SELECT * INTO v_member FROM iam.tenant_memberships WHERE tenant_id = p_tenant AND user_id = p_admin;
  IF FOUND AND NOT v_member.is_platform_support THEN
    RAISE EXCEPTION 'this admin is a regular member of the tenant; sign in normally instead';
  END IF;
  IF NOT FOUND THEN
    INSERT INTO iam.tenant_memberships (tenant_id, user_id, status, is_platform_support)
    VALUES (p_tenant, p_admin, 'active', true) RETURNING * INTO v_member;
  ELSE
    UPDATE iam.tenant_memberships SET status = 'active', left_at = NULL
     WHERE tenant_id = p_tenant AND id = v_member.id;
  END IF;

  INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id, valid_from, valid_to)
  VALUES (p_tenant, v_member.id, v_role, v_root, now(), v_expires)
  ON CONFLICT (tenant_id, membership_id, role_id, org_unit_id)
  DO UPDATE SET valid_from = now(), valid_to = EXCLUDED.valid_to;

  -- one open session per admin and tenant
  UPDATE platform.support_sessions SET ended_at = now()
   WHERE tenant_id = p_tenant AND admin_user_id = p_admin AND ended_at IS NULL;

  INSERT INTO platform.support_sessions (tenant_id, admin_user_id, membership_id, reason, expires_at)
  VALUES (p_tenant, p_admin, v_member.id, p_reason, v_expires) RETURNING * INTO v_session;
  RETURN v_session;
END $$;

CREATE FUNCTION platform.end_support_session(p_session uuid)
RETURNS platform.support_sessions LANGUAGE plpgsql AS $$
DECLARE
  v_session platform.support_sessions;
BEGIN
  UPDATE platform.support_sessions SET ended_at = COALESCE(ended_at, now())
   WHERE id = p_session RETURNING * INTO v_session;
  IF NOT FOUND THEN RAISE EXCEPTION 'support session not found'; END IF;
  PERFORM set_config('app.tenant_id', v_session.tenant_id::text, true);

  UPDATE iam.tenant_memberships SET status = 'suspended'
   WHERE tenant_id = v_session.tenant_id AND id = v_session.membership_id AND is_platform_support;
  UPDATE iam.membership_roles SET valid_to = greatest(valid_from + interval '1 second', now())
   WHERE tenant_id = v_session.tenant_id AND membership_id = v_session.membership_id
     AND (valid_to IS NULL OR valid_to > now());
  RETURN v_session;
END $$;
-- +goose StatementEnd

GRANT EXECUTE ON FUNCTION platform.provision_tenant(jsonb),
                          platform.open_support_session(uuid, uuid, text, integer),
                          platform.end_support_session(uuid)
  TO app_platform;
REVOKE EXECUTE ON FUNCTION platform.provision_tenant(jsonb),
                           platform.open_support_session(uuid, uuid, text, integer),
                           platform.end_support_session(uuid)
  FROM PUBLIC;

-- +goose Down
DROP FUNCTION IF EXISTS platform.end_support_session(uuid);
DROP FUNCTION IF EXISTS platform.open_support_session(uuid, uuid, text, integer);
DROP FUNCTION IF EXISTS platform.provision_tenant(jsonb);
DROP FUNCTION IF EXISTS org.ensure_terminal_sequences(uuid);
DROP TABLE IF EXISTS iam.terminal_devices, iam.terminal_pairing_codes;
DROP TABLE IF EXISTS platform.support_sessions, platform.admin_audit, platform.platform_admins;
ALTER TABLE iam.tenant_memberships DROP COLUMN IF EXISTS is_platform_support;
REVOKE USAGE ON SEQUENCE app.change_seq FROM app_platform;
