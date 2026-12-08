-- +goose Up
-- =============================================================================
-- 00012 SALES SETUP — tenders, cash sessions (shifts) and the cash ledger,
-- terminal fiscal counters, X/Z readings (PH BIR as data, any country).
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS sales;
GRANT USAGE ON SCHEMA sales TO app_user, app_readonly, app_platform;

-- ------------------------------------------------------------------ tenders --
CREATE TABLE sales.tender_types (
  tenant_id            uuid         NOT NULL REFERENCES platform.tenants (id),
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  code                 citext       NOT NULL,
  name                 text         NOT NULL,
  kind                 text         NOT NULL CHECK (kind IN ('cash','card','ewallet','bank_transfer','gift_card',
                                                            'store_credit','voucher','loyalty_points','on_account')),
  currency_code        char(3)      REFERENCES ref.currencies (code),   -- NULL = location currency / any
  requires_reference   boolean      NOT NULL DEFAULT false,
  opens_drawer         boolean      NOT NULL DEFAULT false,
  allows_change        boolean      NOT NULL DEFAULT false,
  is_foreign_currency  boolean      NOT NULL DEFAULT false,
  sort_order           integer      NOT NULL DEFAULT 0,
  status               text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at           timestamptz  NOT NULL DEFAULT now(),
  updated_at           timestamptz  NOT NULL DEFAULT now(),
  created_by           uuid         DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer      NOT NULL DEFAULT 1,
  change_seq           bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  CHECK (NOT allows_change OR kind = 'cash'),
  CHECK (NOT is_foreign_currency OR currency_code IS NOT NULL)
);
SELECT app.register_table('sales.tender_types');

-- Which tenders are enabled per org node; nearest node wins (like assortments).
CREATE TABLE sales.location_tenders (
  tenant_id       uuid         NOT NULL,
  id              uuid         NOT NULL DEFAULT uuidv7(),
  org_unit_id     uuid         NOT NULL,
  tender_type_id  uuid         NOT NULL,
  is_enabled      boolean      NOT NULL DEFAULT true,
  sort_order      integer,
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  change_seq      bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, org_unit_id, tender_type_id),
  FOREIGN KEY (tenant_id, org_unit_id)    REFERENCES org.org_units (tenant_id, id),
  FOREIGN KEY (tenant_id, tender_type_id) REFERENCES sales.tender_types (tenant_id, id)
);
SELECT app.register_table('sales.location_tenders');

-- +goose StatementBegin
-- Tenders usable at a location. With no location_tenders rows anywhere on the
-- path, every active tender is enabled.
CREATE FUNCTION sales.effective_tenders(p_location_id uuid)
RETURNS SETOF sales.tender_types LANGUAGE sql STABLE AS $$
  WITH node AS (
    SELECT lu.path FROM org.locations l
      JOIN org.org_units lu ON lu.tenant_id = l.tenant_id AND lu.id = l.org_unit_id
     WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id),
  ovr AS (
    SELECT DISTINCT ON (lt.tender_type_id) lt.tender_type_id, lt.is_enabled, lt.sort_order
      FROM node
      JOIN org.org_units ou ON ou.tenant_id = app.current_tenant_id() AND ou.path @> node.path
      JOIN sales.location_tenders lt ON lt.tenant_id = ou.tenant_id AND lt.org_unit_id = ou.id
     ORDER BY lt.tender_type_id, ou.depth DESC)
  SELECT t.* FROM sales.tender_types t
    LEFT JOIN ovr ON ovr.tender_type_id = t.id
   WHERE t.tenant_id = app.current_tenant_id() AND t.status = 'active'
     AND COALESCE(ovr.is_enabled, true)
   ORDER BY COALESCE(ovr.sort_order, t.sort_order), t.code
$$;
-- +goose StatementEnd

-- ------------------------------------------------------------ cash sessions --
CREATE TABLE sales.cash_sessions (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  terminal_id    uuid           NOT NULL,
  location_id    uuid           NOT NULL,
  business_date  date           NOT NULL,
  currency_code  char(3)        NOT NULL REFERENCES ref.currencies (code),
  opened_by      uuid           NOT NULL DEFAULT app.current_user_id(),
  opened_at      timestamptz    NOT NULL DEFAULT now(),
  opening_float  numeric(19,4)  NOT NULL DEFAULT 0 CHECK (opening_float >= 0),
  closed_by      uuid,
  closed_at      timestamptz,
  expected_cash  numeric(19,4),
  counted_cash   numeric(19,4),
  variance       numeric(19,4),
  status         text           NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed','reconciled')),
  notes          text,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  updated_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
CREATE UNIQUE INDEX uq_cash_sessions_one_open ON sales.cash_sessions (tenant_id, terminal_id) WHERE status = 'open';
CREATE INDEX ix_cash_sessions_date ON sales.cash_sessions (tenant_id, location_id, business_date);
SELECT app.register_table('sales.cash_sessions');
SELECT app.enable_location_scope('sales.cash_sessions', 'location_id');

-- Append-only drawer ledger. Signed amount in the drawer currency:
-- + into the drawer, - out of it. One currency per row (foreign cash too).
CREATE TABLE sales.cash_movements (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  cash_session_id  uuid           NOT NULL,
  location_id      uuid           NOT NULL,
  currency_code    char(3)        NOT NULL REFERENCES ref.currencies (code),
  movement_type    text           NOT NULL CHECK (movement_type IN
                     ('float','pay_in','pay_out','drop','sale_cash','change_given','refund_cash','void_cash')),
  amount           numeric(19,4)  NOT NULL CHECK (amount <> 0),
  reason           text,
  source_doc_type  text,
  source_doc_id    uuid,
  created_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, cash_session_id) REFERENCES sales.cash_sessions (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id)     REFERENCES org.locations (tenant_id, id),
  -- direction by type; void_cash reverses a sale's net cash per currency (either sign)
  CHECK (movement_type = 'void_cash' OR (movement_type IN ('float','pay_in','sale_cash')) = (amount > 0))
);
CREATE INDEX ix_cash_movements_session ON sales.cash_movements (tenant_id, cash_session_id);
SELECT app.register_table('sales.cash_movements');
REVOKE UPDATE, DELETE ON sales.cash_movements FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.cash_movements', 'location_id');

CREATE TABLE sales.cash_counts (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  cash_session_id  uuid           NOT NULL,
  location_id      uuid           NOT NULL,
  count_type       text           NOT NULL DEFAULT 'closing' CHECK (count_type IN ('interim','closing')),
  currency_code    char(3)        NOT NULL REFERENCES ref.currencies (code),
  denominations    jsonb          NOT NULL DEFAULT '{}',     -- {"1000": 3, "500": 2, "1": 7}
  total            numeric(19,4)  NOT NULL CHECK (total >= 0),
  counted_at       timestamptz    NOT NULL DEFAULT now(),
  counted_by       uuid           DEFAULT app.current_user_id(),
  created_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, cash_session_id) REFERENCES sales.cash_sessions (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id)     REFERENCES org.locations (tenant_id, id)
);
SELECT app.register_table('sales.cash_counts');
REVOKE UPDATE, DELETE ON sales.cash_counts FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.cash_counts', 'location_id');

-- ----------------------------------------------------------- fiscal counters --
-- One hot row per terminal, updated inside post_sale (acceptable contention:
-- a terminal rings one sale at a time). accumulated_grand_total never resets
-- or decreases.
CREATE TABLE sales.terminal_fiscal_counters (
  tenant_id                uuid           NOT NULL,
  terminal_id              uuid           NOT NULL,
  location_id              uuid           NOT NULL,
  accumulated_grand_total  numeric(19,4)  NOT NULL DEFAULT 0,
  last_invoice_no          text,
  last_return_no           text,
  sales_count              bigint         NOT NULL DEFAULT 0,
  void_count               bigint         NOT NULL DEFAULT 0,
  void_amount              numeric(19,4)  NOT NULL DEFAULT 0,
  return_count             bigint         NOT NULL DEFAULT 0,
  return_amount            numeric(19,4)  NOT NULL DEFAULT 0,
  z_counter                integer        NOT NULL DEFAULT 0,
  last_z_at                timestamptz,
  reset_counter            integer        NOT NULL DEFAULT 0,
  updated_at               timestamptz    NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, terminal_id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
SELECT app.register_table('sales.terminal_fiscal_counters');
REVOKE DELETE ON sales.terminal_fiscal_counters FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.terminal_fiscal_counters', 'location_id');

-- +goose StatementBegin
CREATE FUNCTION sales.tg_agt_never_decreases() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.accumulated_grand_total < OLD.accumulated_grand_total THEN
    RAISE EXCEPTION 'accumulated grand total can never decrease';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_agt BEFORE UPDATE ON sales.terminal_fiscal_counters
  FOR EACH ROW EXECUTE FUNCTION sales.tg_agt_never_decreases();

-- X (per cash session, any number) and Z (per terminal x business date, once)
-- readings: immutable snapshots of the day's totals.
CREATE TABLE sales.fiscal_readings (
  tenant_id             uuid           NOT NULL,
  id                    uuid           NOT NULL DEFAULT uuidv7(),
  reading_type          text           NOT NULL CHECK (reading_type IN ('x','z')),
  terminal_id           uuid           NOT NULL,
  location_id           uuid           NOT NULL,
  business_date         date           NOT NULL,
  cash_session_id       uuid,                                  -- X readings
  reading_no            integer,                               -- Z counter
  currency_code         char(3)        NOT NULL,
  beginning_invoice_no  text,
  ending_invoice_no     text,
  sales_count           integer        NOT NULL DEFAULT 0,
  gross_sales           numeric(19,4)  NOT NULL DEFAULT 0,
  discount_total        numeric(19,4)  NOT NULL DEFAULT 0,
  net_sales             numeric(19,4)  NOT NULL DEFAULT 0,
  vatable_sales         numeric(19,4)  NOT NULL DEFAULT 0,
  vat_exempt_sales      numeric(19,4)  NOT NULL DEFAULT 0,
  zero_rated_sales      numeric(19,4)  NOT NULL DEFAULT 0,
  vat_amount            numeric(19,4)  NOT NULL DEFAULT 0,
  void_count            integer        NOT NULL DEFAULT 0,
  void_amount           numeric(19,4)  NOT NULL DEFAULT 0,
  return_count          integer        NOT NULL DEFAULT 0,
  return_amount         numeric(19,4)  NOT NULL DEFAULT 0,
  discounts_by_type     jsonb          NOT NULL DEFAULT '{}',
  tenders               jsonb          NOT NULL DEFAULT '{}',
  agt_before            numeric(19,4),
  agt_after             numeric(19,4),
  generated_at          timestamptz    NOT NULL DEFAULT now(),
  generated_by          uuid           DEFAULT app.current_user_id(),
  created_at            timestamptz    NOT NULL DEFAULT now(),
  created_by            uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id)     REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id)     REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, cash_session_id) REFERENCES sales.cash_sessions (tenant_id, id)
);
CREATE UNIQUE INDEX uq_z_reading ON sales.fiscal_readings (tenant_id, terminal_id, business_date) WHERE reading_type = 'z';
SELECT app.register_table('sales.fiscal_readings');
REVOKE UPDATE, DELETE ON sales.fiscal_readings FROM app_user, app_platform;
SELECT app.enable_location_scope('sales.fiscal_readings', 'location_id');
CREATE VIEW sales.z_readings WITH (security_invoker = true) AS
  SELECT * FROM sales.fiscal_readings WHERE reading_type = 'z';
CREATE VIEW sales.x_readings WITH (security_invoker = true) AS
  SELECT * FROM sales.fiscal_readings WHERE reading_type = 'x';
GRANT SELECT ON sales.z_readings, sales.x_readings TO app_user, app_readonly, app_platform;

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('sales.view',  'retail_core', 'View sales, returns and readings'),
  ('sales.setup', 'retail_core', 'Manage tenders and fiscal settings'),
  ('fiscal.reading', 'retail_core', 'Generate X / Z readings');

-- ---------------------------------------------------------- cash functions --
-- +goose StatementBegin
CREATE FUNCTION sales.open_cash_session(p_terminal_id uuid, p_opening_float numeric DEFAULT 0, p_notes text DEFAULT NULL)
RETURNS sales.cash_sessions LANGUAGE plpgsql AS $$
DECLARE t org.terminals%ROWTYPE; l org.locations%ROWTYPE; s sales.cash_sessions%ROWTYPE;
BEGIN
  SELECT * INTO t FROM org.terminals WHERE tenant_id = app.current_tenant_id() AND id = p_terminal_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'terminal % not found', p_terminal_id; END IF;
  IF t.status <> 'active' THEN RAISE EXCEPTION 'terminal % is %', t.code, t.status; END IF;
  SELECT * INTO l FROM org.locations WHERE tenant_id = t.tenant_id AND id = t.location_id;
  INSERT INTO sales.cash_sessions (tenant_id, terminal_id, location_id, business_date, currency_code, opening_float, notes)
  VALUES (t.tenant_id, t.id, l.id, (now() AT TIME ZONE l.timezone)::date, l.currency_code, COALESCE(p_opening_float, 0), p_notes)
  RETURNING * INTO s;
  IF s.opening_float > 0 THEN
    INSERT INTO sales.cash_movements (tenant_id, cash_session_id, location_id, currency_code, movement_type, amount, reason)
    VALUES (s.tenant_id, s.id, s.location_id, s.currency_code, 'float', s.opening_float, 'opening float');
  END IF;
  INSERT INTO sales.terminal_fiscal_counters (tenant_id, terminal_id, location_id)
  VALUES (t.tenant_id, t.id, l.id) ON CONFLICT DO NOTHING;
  RETURN s;
EXCEPTION WHEN unique_violation THEN
  RAISE EXCEPTION 'terminal % already has an open cash session', t.code;
END $$;

-- pay_in (+), pay_out (-), drop (-, cash removed to the safe). p_amount > 0.
CREATE FUNCTION sales.cash_operation(p_session_id uuid, p_type text, p_amount numeric,
                                     p_reason text, p_currency char(3) DEFAULT NULL)
RETURNS sales.cash_movements LANGUAGE plpgsql AS $$
DECLARE s sales.cash_sessions%ROWTYPE; m sales.cash_movements%ROWTYPE;
BEGIN
  IF p_type NOT IN ('pay_in','pay_out','drop') THEN RAISE EXCEPTION 'invalid cash operation %', p_type; END IF;
  IF p_amount IS NULL OR p_amount <= 0 THEN RAISE EXCEPTION 'amount must be positive'; END IF;
  IF COALESCE(trim(p_reason), '') = '' THEN RAISE EXCEPTION 'a reason is required'; END IF;
  SELECT * INTO s FROM sales.cash_sessions WHERE tenant_id = app.current_tenant_id() AND id = p_session_id;
  IF NOT FOUND OR s.status <> 'open' THEN RAISE EXCEPTION 'cash session is not open'; END IF;
  INSERT INTO sales.cash_movements (tenant_id, cash_session_id, location_id, currency_code, movement_type, amount, reason)
  VALUES (s.tenant_id, s.id, s.location_id, COALESCE(p_currency, s.currency_code), p_type,
          CASE WHEN p_type = 'pay_in' THEN p_amount ELSE -p_amount END, p_reason)
  RETURNING * INTO m;
  RETURN m;
END $$;

-- Expected cash in the session currency:
--   float + cash sales - change - refunds - voids + pay-ins - pay-outs - drops
CREATE FUNCTION sales.expected_cash(p_session_id uuid, p_currency char(3) DEFAULT NULL)
RETURNS numeric LANGUAGE sql STABLE AS $$
  SELECT COALESCE(sum(m.amount), 0)
    FROM sales.cash_movements m
    JOIN sales.cash_sessions s ON s.tenant_id = m.tenant_id AND s.id = m.cash_session_id
   WHERE m.tenant_id = app.current_tenant_id() AND m.cash_session_id = p_session_id
     AND m.currency_code = COALESCE(p_currency, s.currency_code)
$$;

-- p_counts: [{"currency_code":"PHP","denominations":{"1000":2},"total":2500}]
-- (or just p_counted for the session currency).
CREATE FUNCTION sales.close_cash_session(p_session_id uuid, p_counted numeric, p_counts jsonb DEFAULT NULL,
                                         p_notes text DEFAULT NULL)
RETURNS sales.cash_sessions LANGUAGE plpgsql AS $$
DECLARE s sales.cash_sessions%ROWTYPE; c jsonb;
BEGIN
  SELECT * INTO s FROM sales.cash_sessions WHERE tenant_id = app.current_tenant_id() AND id = p_session_id FOR UPDATE;
  IF NOT FOUND OR s.status <> 'open' THEN RAISE EXCEPTION 'cash session is not open'; END IF;
  IF p_counts IS NOT NULL THEN
    FOR c IN SELECT * FROM jsonb_array_elements(p_counts) LOOP
      INSERT INTO sales.cash_counts (tenant_id, cash_session_id, location_id, currency_code, denominations, total)
      VALUES (s.tenant_id, s.id, s.location_id, COALESCE(c ->> 'currency_code', s.currency_code),
              COALESCE(c -> 'denominations', '{}'), (c ->> 'total')::numeric);
    END LOOP;
  ELSE
    INSERT INTO sales.cash_counts (tenant_id, cash_session_id, location_id, currency_code, total)
    VALUES (s.tenant_id, s.id, s.location_id, s.currency_code, p_counted);
  END IF;
  UPDATE sales.cash_sessions
     SET status = 'closed', closed_at = now(), closed_by = app.current_user_id(),
         expected_cash = sales.expected_cash(s.id), counted_cash = p_counted,
         variance = p_counted - sales.expected_cash(s.id), notes = COALESCE(p_notes, notes)
   WHERE tenant_id = s.tenant_id AND id = s.id RETURNING * INTO s;
  RETURN s;
END $$;
-- +goose StatementEnd

-- +goose Down
DELETE FROM iam.permissions WHERE code IN ('sales.view','sales.setup','fiscal.reading');
DROP FUNCTION IF EXISTS sales.close_cash_session(uuid, numeric, jsonb, text);
DROP FUNCTION IF EXISTS sales.expected_cash(uuid, char);
DROP FUNCTION IF EXISTS sales.cash_operation(uuid, text, numeric, text, char);
DROP FUNCTION IF EXISTS sales.open_cash_session(uuid, numeric, text);
DROP VIEW IF EXISTS sales.x_readings, sales.z_readings;
DROP TABLE IF EXISTS sales.fiscal_readings, sales.terminal_fiscal_counters, sales.cash_counts,
  sales.cash_movements, sales.cash_sessions, sales.location_tenders, sales.tender_types CASCADE;
DROP FUNCTION IF EXISTS sales.tg_agt_never_decreases();
DROP FUNCTION IF EXISTS sales.effective_tenders(uuid);
DROP SCHEMA IF EXISTS sales CASCADE;
