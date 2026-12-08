-- +goose Up
-- =============================================================================
-- 00019 AUDIT — append-only change log (partitioned monthly) written by a
-- generic trigger on sensitive tables, plus a business-event view built from
-- the sales/cash tables themselves (voids, overrides, drawer operations ...).
-- The API sets app.request_id / app.client_ip / app.api_client_id /
-- app.terminal_id per transaction so every row says who did it and from where.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS audit;
GRANT USAGE ON SCHEMA audit TO app_user, app_readonly, app_platform;

CREATE TABLE audit.audit_log (
  tenant_id            uuid         NOT NULL,
  occurred_at          timestamptz  NOT NULL DEFAULT now(),
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  actor_user_id        uuid,
  actor_api_client_id  uuid,
  ip                   text,
  terminal_id          uuid,
  request_id           text,
  action               text         NOT NULL CHECK (action IN ('insert','update','delete')),
  entity_type          text         NOT NULL,                  -- schema.table
  entity_id            uuid,
  before               jsonb,
  after                jsonb,                                  -- update: changed columns only
  PRIMARY KEY (tenant_id, occurred_at, id)
) PARTITION BY RANGE (occurred_at);
CREATE INDEX ix_audit_entity ON audit.audit_log (tenant_id, entity_type, entity_id, occurred_at);
CREATE INDEX ix_audit_actor  ON audit.audit_log (tenant_id, actor_user_id, occurred_at);
SELECT app.register_table('audit.audit_log');
REVOKE UPDATE, DELETE ON audit.audit_log FROM app_user, app_platform;
SELECT app.ensure_monthly_partitions('audit.audit_log', 3, 1);

-- +goose StatementBegin
CREATE FUNCTION app.setting_uuid(p_name text) RETURNS uuid LANGUAGE sql STABLE AS $$
  SELECT NULLIF(current_setting(p_name, true), '')::uuid
$$;

-- Generic row audit. Noise columns (version, timestamps, change_seq) are
-- left out of the diff; an update that changes nothing else is not logged.
CREATE FUNCTION app.tg_audit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  v_old    jsonb := CASE WHEN TG_OP <> 'INSERT' THEN to_jsonb(OLD) END;
  v_new    jsonb := CASE WHEN TG_OP <> 'DELETE' THEN to_jsonb(NEW) END;
  v_row    jsonb;
  v_noise  text[] := ARRAY['updated_at','updated_by','version','change_seq','created_at','created_by'];
  v_after  jsonb := v_new;
  v_before jsonb := v_old;
  k        text;
BEGIN
  v_row := COALESCE(v_new, v_old);
  IF TG_OP = 'UPDATE' THEN
    v_after := '{}'; v_before := '{}';
    FOR k IN SELECT jsonb_object_keys(v_new) LOOP
      IF NOT k = ANY (v_noise) AND v_new -> k IS DISTINCT FROM v_old -> k THEN
        v_after  := v_after  || jsonb_build_object(k, v_new -> k);
        v_before := v_before || jsonb_build_object(k, v_old -> k);
      END IF;
    END LOOP;
    IF v_after = '{}' THEN RETURN NULL; END IF;
  END IF;
  INSERT INTO audit.audit_log (tenant_id, actor_user_id, actor_api_client_id, ip, terminal_id, request_id,
                               action, entity_type, entity_id, before, after)
  VALUES ((v_row ->> 'tenant_id')::uuid, app.current_user_id(), app.setting_uuid('app.api_client_id'),
          NULLIF(current_setting('app.client_ip', true), ''), app.setting_uuid('app.terminal_id'),
          NULLIF(current_setting('app.request_id', true), ''),
          lower(TG_OP), TG_TABLE_SCHEMA || '.' || TG_TABLE_NAME,
          CASE WHEN v_row ? 'id' THEN (v_row ->> 'id')::uuid END,
          v_before, v_after);
  RETURN NULL;
END $$;

-- Attach the audit trigger to a table.
CREATE FUNCTION app.enable_audit(p_tbl regclass) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE format('CREATE TRIGGER trg_audit AFTER INSERT OR UPDATE OR DELETE ON %s
                  FOR EACH ROW EXECUTE FUNCTION app.tg_audit()', p_tbl);
END $$;
-- +goose StatementEnd

-- Sensitive tables (Plan §8): prices, discounts, promotions, policies, roles,
-- permissions, memberships, tax, fiscal, numbering, terminals (+ tenders, suppliers).
SELECT app.enable_audit(t) FROM unnest(ARRAY[
  'pricing.price_lists', 'pricing.price_list_items', 'pricing.price_list_assignments', 'pricing.discount_types',
  'pricing.promotions', 'pricing.coupons', 'org.org_policies', 'iam.roles', 'iam.role_permissions',
  'iam.tenant_memberships', 'iam.membership_roles', 'iam.api_clients', 'tax.tax_rates', 'tax.fiscal_profiles',
  'org.document_sequences', 'org.terminals', 'sales.tender_types', 'purchasing.suppliers',
  'platform.tenant_settings', 'platform.tenant_features']::regclass[]) AS t;

-- Business events taken from the documents themselves (no extra writes).
CREATE VIEW audit.v_business_events WITH (security_invoker = true) AS
  SELECT s.tenant_id, s.voided_at AS occurred_at, 'sale.voided' AS event, s.voided_by AS actor_user_id,
         s.location_id, s.terminal_id, 'sale' AS doc_type, s.id AS doc_id, s.doc_no, s.total AS amount,
         s.void_reason AS reason
    FROM sales.sales s WHERE s.status = 'voided'
  UNION ALL
  SELECT l.tenant_id, l.created_at, 'price.override', l.price_override_by, l.location_id, s.terminal_id,
         'sale', s.id, s.doc_no, l.unit_price, 'list price ' || COALESCE(l.list_price::text, 'none')
    FROM sales.sale_lines l
    JOIN sales.sales s ON s.tenant_id = l.tenant_id AND s.business_date = l.business_date AND s.id = l.sale_id
   WHERE l.price_override_by IS NOT NULL
  UNION ALL
  SELECT d.tenant_id, d.created_at, 'discount.manual', d.created_by, s.location_id, s.terminal_id,
         'sale', s.id, s.doc_no, d.amount, d.code
    FROM sales.sale_line_discounts d
    JOIN sales.sales s ON s.tenant_id = d.tenant_id AND s.business_date = d.business_date AND s.id = d.sale_id
    JOIN pricing.discount_types dt ON dt.tenant_id = d.tenant_id AND dt.id = d.discount_type_id
   WHERE NOT dt.is_statutory
  UNION ALL
  SELECT m.tenant_id, m.created_at, 'drawer.' || m.movement_type, m.created_by, m.location_id, cs.terminal_id,
         'cash_session', m.cash_session_id, NULL, m.amount, m.reason
    FROM sales.cash_movements m
    JOIN sales.cash_sessions cs ON cs.tenant_id = m.tenant_id AND cs.id = m.cash_session_id
   WHERE m.movement_type IN ('pay_in','pay_out','drop')
  UNION ALL
  SELECT r.tenant_id, r.created_at, 'sale.returned', r.created_by, r.location_id, r.terminal_id,
         'sale_return', r.id, r.doc_no, r.refund_total, r.reason
    FROM sales.sale_returns r;
GRANT SELECT ON audit.v_business_events TO app_user, app_readonly, app_platform;

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('audit.view', 'retail_core', 'View the audit log and business events');

-- +goose Down
DELETE FROM iam.permissions WHERE code = 'audit.view';
DROP VIEW IF EXISTS audit.v_business_events;
DO $$
DECLARE t text;
BEGIN
  FOREACH t IN ARRAY ARRAY['pricing.price_lists','pricing.price_list_items','pricing.price_list_assignments',
    'pricing.discount_types','pricing.promotions','pricing.coupons','org.org_policies','iam.roles','iam.role_permissions',
    'iam.tenant_memberships','iam.membership_roles','iam.api_clients','tax.tax_rates','tax.fiscal_profiles',
    'org.document_sequences','org.terminals','sales.tender_types','purchasing.suppliers',
    'platform.tenant_settings','platform.tenant_features'] LOOP
    EXECUTE format('DROP TRIGGER IF EXISTS trg_audit ON %s', t);
  END LOOP;
END $$;
DROP FUNCTION IF EXISTS app.enable_audit(regclass);
DROP FUNCTION IF EXISTS app.tg_audit();
DROP FUNCTION IF EXISTS app.setting_uuid(text);
DROP TABLE IF EXISTS audit.audit_log CASCADE;
DROP SCHEMA IF EXISTS audit CASCADE;
