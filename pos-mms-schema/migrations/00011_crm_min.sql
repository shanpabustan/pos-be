-- +goose Up
-- =============================================================================
-- 00011 CRM (minimal) — customer groups and customers, needed by sales.
-- Adds the FKs that pricing deferred (customer groups, coupon holders).
-- Loyalty / stored value arrive in Phase 4 (00017).
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS crm;
GRANT USAGE ON SCHEMA crm TO app_user, app_readonly, app_platform;

CREATE TABLE crm.customer_groups (
  tenant_id    uuid         NOT NULL REFERENCES platform.tenants (id),
  id           uuid         NOT NULL DEFAULT uuidv7(),
  code         citext       NOT NULL,
  name         text         NOT NULL,
  description  text,
  status       text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  change_seq   bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
SELECT app.register_table('crm.customer_groups');

CREATE TABLE crm.customers (
  tenant_id          uuid         NOT NULL REFERENCES platform.tenants (id),
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  customer_no        text         NOT NULL,                  -- set by trigger when omitted
  name               text         NOT NULL,
  phone              text,
  email              citext,
  birth_date         date,
  tax_id             text,
  addresses          jsonb        NOT NULL DEFAULT '[]',
  consent            jsonb        NOT NULL DEFAULT '{}',     -- {"marketing_sms":{"granted":true,"at":"..."}} (DPA / GDPR)
  home_location_id   uuid,
  customer_group_id  uuid,
  status             text         NOT NULL DEFAULT 'active'
                     CHECK (status IN ('active','inactive','blocked','anonymized')),
  notes              text,
  tags               text[]       NOT NULL DEFAULT '{}',
  attributes         jsonb        NOT NULL DEFAULT '{}',
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, customer_no),
  FOREIGN KEY (tenant_id, home_location_id)  REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_group_id) REFERENCES crm.customer_groups (tenant_id, id)
);
CREATE UNIQUE INDEX uq_customers_email ON crm.customers (tenant_id, email) WHERE email IS NOT NULL AND status <> 'anonymized';
CREATE INDEX ix_customers_phone ON crm.customers (tenant_id, phone) WHERE phone IS NOT NULL;
CREATE INDEX ix_customers_group ON crm.customers (tenant_id, customer_group_id);
CREATE INDEX ix_customers_name  ON crm.customers (tenant_id, lower(name) text_pattern_ops);

-- +goose StatementBegin
-- customer_no from document_sequences('customer'), else a short id-based code.
CREATE FUNCTION crm.tg_customer_no() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.customer_no IS NULL OR NEW.customer_no = '' THEN
    NEW.customer_no := COALESCE(org.issue_document_number('customer', NEW.home_location_id),
                                'C' || upper(substr(replace(NEW.id::text, '-', ''), 13, 12)));
  END IF;
  RETURN NEW;
END $$;

-- Data-privacy erasure: keep the row (sales reference it) but strip PII.
CREATE FUNCTION crm.anonymize_customer(p_id uuid) RETURNS crm.customers LANGUAGE plpgsql AS $$
DECLARE c crm.customers%ROWTYPE;
BEGIN
  UPDATE crm.customers
     SET name = 'Anonymized customer', phone = NULL, email = NULL, birth_date = NULL, tax_id = NULL,
         addresses = '[]', notes = NULL, attributes = '{}', tags = '{}',
         consent = jsonb_build_object('anonymized_at', now()), status = 'anonymized'
   WHERE tenant_id = app.current_tenant_id() AND id = p_id
  RETURNING * INTO c;
  IF NOT FOUND THEN RAISE EXCEPTION 'customer % not found', p_id; END IF;
  RETURN c;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_customer_no BEFORE INSERT ON crm.customers
  FOR EACH ROW EXECUTE FUNCTION crm.tg_customer_no();
SELECT app.register_table('crm.customers');

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('crm.view',   'retail_core', 'View customers'),
  ('crm.manage', 'retail_core', 'Create / edit / anonymize customers');

-- Deferred FKs from Phase 1 (pricing).
ALTER TABLE pricing.price_list_assignments ADD CONSTRAINT fk_pla_customer_group
  FOREIGN KEY (tenant_id, customer_group_id) REFERENCES crm.customer_groups (tenant_id, id);
ALTER TABLE pricing.promotion_assignments ADD CONSTRAINT fk_promo_assign_customer_group
  FOREIGN KEY (tenant_id, customer_group_id) REFERENCES crm.customer_groups (tenant_id, id);
ALTER TABLE pricing.coupons ADD CONSTRAINT fk_coupons_customer
  FOREIGN KEY (tenant_id, issued_to_customer_id) REFERENCES crm.customers (tenant_id, id);

-- +goose Down
DELETE FROM iam.permissions WHERE code IN ('crm.view','crm.manage');
ALTER TABLE pricing.coupons DROP CONSTRAINT IF EXISTS fk_coupons_customer;
ALTER TABLE pricing.promotion_assignments DROP CONSTRAINT IF EXISTS fk_promo_assign_customer_group;
ALTER TABLE pricing.price_list_assignments DROP CONSTRAINT IF EXISTS fk_pla_customer_group;
DROP FUNCTION IF EXISTS crm.anonymize_customer(uuid);
DROP TABLE IF EXISTS crm.customers, crm.customer_groups CASCADE;
DROP FUNCTION IF EXISTS crm.tg_customer_no();
DROP SCHEMA IF EXISTS crm CASCADE;
