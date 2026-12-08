-- +goose Up
-- =============================================================================
-- 00005 FINANCE / TAX / FISCAL
-- Exchange rates, configurable tax engine (jurisdiction x category x dated
-- rate) and country fiscal-compliance profiles (e.g. PH BIR).
-- Tax rules are tenant-level data; the platform seeds country templates at
-- tenant provisioning so nothing country-specific is hard-coded in schema.
-- =============================================================================

-- ---------------------------------------------------------- exchange_rates --
CREATE TABLE finance.exchange_rates (
  tenant_id       uuid           NOT NULL REFERENCES platform.tenants (id),
  id              uuid           NOT NULL DEFAULT uuidv7(),
  base_currency   char(3)        NOT NULL REFERENCES ref.currencies (code),
  quote_currency  char(3)        NOT NULL REFERENCES ref.currencies (code),
  rate_type       text           NOT NULL DEFAULT 'spot'
                  CHECK (rate_type IN ('spot','pos_tender','accounting','budget')),
  rate            numeric(20,10) NOT NULL CHECK (rate > 0),   -- 1 base = rate quote
  valid_from      timestamptz    NOT NULL,
  source          text,                                         -- 'BSP','manual','openexchangerates'
  created_at      timestamptz    NOT NULL DEFAULT now(),
  created_by      uuid           DEFAULT app.current_user_id(),
  change_seq      bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, base_currency, quote_currency, rate_type, valid_from),
  CHECK (base_currency <> quote_currency)
);
SELECT app.register_table('finance.exchange_rates');

-- +goose StatementBegin
-- Latest rate effective at p_at. Tries direct, then inverse.
CREATE FUNCTION finance.rate_at(p_from char(3), p_to char(3), p_rate_type text DEFAULT 'spot',
                                p_at timestamptz DEFAULT now())
RETURNS numeric LANGUAGE sql STABLE AS $$
  SELECT CASE WHEN p_from = p_to THEN 1::numeric ELSE (
    SELECT r FROM (
      SELECT rate AS r, valid_from FROM finance.exchange_rates
       WHERE tenant_id = app.current_tenant_id() AND base_currency = p_from
         AND quote_currency = p_to AND rate_type = p_rate_type AND valid_from <= p_at
      UNION ALL
      SELECT 1 / rate, valid_from FROM finance.exchange_rates
       WHERE tenant_id = app.current_tenant_id() AND base_currency = p_to
         AND quote_currency = p_from AND rate_type = p_rate_type AND valid_from <= p_at
    ) x ORDER BY valid_from DESC LIMIT 1) END
$$;
-- +goose StatementEnd

-- ------------------------------------------------------------- tax engine --
CREATE TABLE tax.jurisdictions (
  tenant_id     uuid         NOT NULL REFERENCES platform.tenants (id),
  id            uuid         NOT NULL DEFAULT uuidv7(),
  parent_id     uuid,                                         -- country > state > city
  country_code  char(2)      NOT NULL REFERENCES ref.countries (code),
  region_code   text,
  code          citext       NOT NULL,
  name          text         NOT NULL,
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  change_seq    bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, parent_id) REFERENCES tax.jurisdictions (tenant_id, id)
);
SELECT app.register_table('tax.jurisdictions');

-- What a product "is" for tax purposes: VATABLE, VAT_EXEMPT, ZERO_RATED ...
CREATE TABLE tax.tax_categories (
  tenant_id    uuid         NOT NULL REFERENCES platform.tenants (id),
  id           uuid         NOT NULL DEFAULT uuidv7(),
  code         citext       NOT NULL,
  name         text         NOT NULL,
  description  text,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  change_seq   bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
SELECT app.register_table('tax.tax_categories');

-- Dated rates per (jurisdiction, category). Multiple tax_codes per pair allow
-- stacked taxes (e.g. VAT + local amusement tax); compound ones apply on top.
CREATE TABLE tax.tax_rates (
  tenant_id         uuid          NOT NULL,
  id                uuid          NOT NULL DEFAULT uuidv7(),
  jurisdiction_id   uuid          NOT NULL,
  tax_category_id   uuid          NOT NULL,
  tax_code          text          NOT NULL CHECK (tax_code ~ '^[A-Z0-9_]+$'),  -- 'VAT','SVC'
  name              text          NOT NULL,                  -- 'VAT 12%'
  calc_method       text          NOT NULL DEFAULT 'percent'
                    CHECK (calc_method IN ('percent','fixed_per_unit')),
  rate              numeric(9,6)  NOT NULL CHECK (rate >= 0), -- 12% => 12.000000
  is_compound       boolean       NOT NULL DEFAULT false,
  priority          smallint      NOT NULL DEFAULT 0,
  report_bucket     text          NOT NULL,                  -- 'vatable','vat_exempt','zero_rated' (fiscal reports)
  valid_from        date          NOT NULL,
  valid_to          date,                                     -- exclusive
  created_at        timestamptz   NOT NULL DEFAULT now(),
  updated_at        timestamptz   NOT NULL DEFAULT now(),
  created_by        uuid          DEFAULT app.current_user_id(),
  updated_by        uuid,
  version           integer       NOT NULL DEFAULT 1,
  change_seq        bigint        NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, jurisdiction_id) REFERENCES tax.jurisdictions (tenant_id, id),
  FOREIGN KEY (tenant_id, tax_category_id) REFERENCES tax.tax_categories (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_to > valid_from),
  -- one active rate per (jurisdiction, category, tax_code) at any date
  EXCLUDE USING gist (tenant_id WITH =, jurisdiction_id WITH =, tax_category_id WITH =,
                      tax_code WITH =, daterange(valid_from, valid_to, '[)') WITH &&)
);
SELECT app.register_table('tax.tax_rates');

-- +goose StatementBegin
-- Rates applicable for a jurisdiction (walking up to parents) on a date.
CREATE FUNCTION tax.rates_for(p_jurisdiction_id uuid, p_tax_category_id uuid, p_on date DEFAULT current_date)
RETURNS SETOF tax.tax_rates LANGUAGE sql STABLE AS $$
  WITH RECURSIVE up AS (
    SELECT id, parent_id FROM tax.jurisdictions
     WHERE tenant_id = app.current_tenant_id() AND id = p_jurisdiction_id
    UNION ALL
    SELECT j.id, j.parent_id FROM tax.jurisdictions j
      JOIN up ON j.tenant_id = app.current_tenant_id() AND j.id = up.parent_id)
  SELECT r.* FROM tax.tax_rates r
   WHERE r.tenant_id = app.current_tenant_id()
     AND r.jurisdiction_id IN (SELECT id FROM up)
     AND r.tax_category_id = p_tax_category_id
     AND r.valid_from <= p_on AND (r.valid_to IS NULL OR r.valid_to > p_on)
   ORDER BY r.priority, r.tax_code
$$;
-- +goose StatementEnd

-- --------------------------------------------------------- fiscal profiles --
-- Country/regulator compliance switches consumed by POS & reporting code.
-- PH_BIR example rules:
--   {"receipt_doc_type":"sales_invoice","receipt_reset":"never",
--    "requires_terminal_permit":true,"accumulated_grand_total":true,
--    "x_reading":true,"z_reading":true,"void_requires_reason":true,
--    "show_vat_breakdown":["vatable","vat_exempt","zero_rated","vat_amount"],
--    "special_discount_codes":["SC","PWD","NAAC","MOV","SOLO_PARENT"]}
CREATE TABLE tax.fiscal_profiles (
  tenant_id     uuid         NOT NULL REFERENCES platform.tenants (id),
  id            uuid         NOT NULL DEFAULT uuidv7(),
  country_code  char(2)      NOT NULL REFERENCES ref.countries (code),
  code          citext       NOT NULL,                       -- 'PH_BIR', 'SG_IRAS', 'NONE'
  name          text         NOT NULL,
  rules         jsonb        NOT NULL DEFAULT '{}',
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  change_seq    bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
SELECT app.register_table('tax.fiscal_profiles');

-- Wire the deferred FKs from 00003.
ALTER TABLE org.legal_entities
  ADD CONSTRAINT fk_legal_entities_fiscal_profile
  FOREIGN KEY (tenant_id, fiscal_profile_id) REFERENCES tax.fiscal_profiles (tenant_id, id);
ALTER TABLE org.locations
  ADD CONSTRAINT fk_locations_tax_jurisdiction
  FOREIGN KEY (tenant_id, tax_jurisdiction_id) REFERENCES tax.jurisdictions (tenant_id, id);

-- +goose Down
ALTER TABLE org.locations      DROP CONSTRAINT IF EXISTS fk_locations_tax_jurisdiction;
ALTER TABLE org.legal_entities DROP CONSTRAINT IF EXISTS fk_legal_entities_fiscal_profile;
DROP FUNCTION IF EXISTS tax.rates_for(uuid, uuid, date);
DROP TABLE IF EXISTS tax.fiscal_profiles, tax.tax_rates, tax.tax_categories, tax.jurisdictions CASCADE;
DROP FUNCTION IF EXISTS finance.rate_at(char, char, text, timestamptz);
DROP TABLE IF EXISTS finance.exchange_rates CASCADE;
