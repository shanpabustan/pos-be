-- +goose Up
-- =============================================================================
-- 00020 REPORTING + HARDENING
--   reporting.*   daily sales / tender / stock summaries with idempotent refresh
--   app.run_partition_maintenance / app.detach_partitions_older_than (cron, as owner)
--   app.v_citus_readiness, app.v_rls_coverage, app.v_security_definer,
--   app.v_data_dictionary  (operational checks)
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS reporting;
GRANT USAGE ON SCHEMA reporting TO app_user, app_readonly, app_platform;

CREATE TABLE reporting.daily_sales_summary (
  tenant_id       uuid           NOT NULL,
  business_date   date           NOT NULL,
  location_id     uuid           NOT NULL,
  variant_id      uuid           NOT NULL,
  sku             text,
  name            text,
  qty             numeric(18,4)  NOT NULL DEFAULT 0,
  gross           numeric(19,4)  NOT NULL DEFAULT 0,
  discount_total  numeric(19,4)  NOT NULL DEFAULT 0,
  net             numeric(19,4)  NOT NULL DEFAULT 0,     -- excl. tax
  tax_total       numeric(19,4)  NOT NULL DEFAULT 0,
  line_total      numeric(19,4)  NOT NULL DEFAULT 0,     -- incl. tax
  cost_total      numeric(19,4)  NOT NULL DEFAULT 0,
  returned_qty    numeric(18,4)  NOT NULL DEFAULT 0,
  returned_amount numeric(19,4)  NOT NULL DEFAULT 0,
  sales_count     integer        NOT NULL DEFAULT 0,
  refreshed_at    timestamptz    NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, business_date, location_id, variant_id)
);
CREATE INDEX ix_dss_variant ON reporting.daily_sales_summary (tenant_id, variant_id, business_date);
SELECT app.register_table('reporting.daily_sales_summary');
SELECT app.enable_location_scope('reporting.daily_sales_summary', 'location_id');

CREATE TABLE reporting.daily_tender_summary (
  tenant_id       uuid           NOT NULL,
  business_date   date           NOT NULL,
  location_id     uuid           NOT NULL,
  tender_type_id  uuid           NOT NULL,
  currency_code   char(3)        NOT NULL,
  payment_count   integer        NOT NULL DEFAULT 0,
  amount          numeric(19,4)  NOT NULL DEFAULT 0,     -- tender currency
  amount_local    numeric(19,4)  NOT NULL DEFAULT 0,     -- sale currency, net of change
  refreshed_at    timestamptz    NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, business_date, location_id, tender_type_id, currency_code)
);
SELECT app.register_table('reporting.daily_tender_summary');
SELECT app.enable_location_scope('reporting.daily_tender_summary', 'location_id');

CREATE TABLE reporting.daily_stock_snapshot (
  tenant_id      uuid           NOT NULL,
  snapshot_date  date           NOT NULL,
  location_id    uuid           NOT NULL,
  variant_id     uuid           NOT NULL,
  on_hand        numeric(18,4)  NOT NULL,
  reserved       numeric(18,4)  NOT NULL,
  on_order       numeric(18,4)  NOT NULL,
  stock_value    numeric(19,4)  NOT NULL,
  refreshed_at   timestamptz    NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, snapshot_date, location_id, variant_id)
);
SELECT app.register_table('reporting.daily_stock_snapshot');
SELECT app.enable_location_scope('reporting.daily_stock_snapshot', 'location_id');

-- +goose StatementBegin
-- Idempotent: replaces the summaries of [p_from, p_to] for the current tenant.
CREATE FUNCTION reporting.refresh_daily(p_from date, p_to date) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE v_t uuid := app.current_tenant_id(); v_n integer;
BEGIN
  DELETE FROM reporting.daily_sales_summary WHERE tenant_id = v_t AND business_date BETWEEN p_from AND p_to;
  INSERT INTO reporting.daily_sales_summary (tenant_id, business_date, location_id, variant_id, sku, name, qty, gross,
     discount_total, net, tax_total, line_total, cost_total, sales_count, returned_qty, returned_amount)
  SELECT v_t, x.business_date, x.location_id, x.variant_id, max(x.sku), max(x.name),
         sum(x.qty), sum(x.gross), sum(x.disc), sum(x.net), sum(x.tax), sum(x.total), sum(x.cost),
         sum(x.cnt), sum(x.rqty), sum(x.ramt)
    FROM (
      SELECT l.business_date, l.location_id, l.variant_id, l.sku, l.name, l.qty, l.gross, l.discount_total AS disc,
             l.net, l.tax_total AS tax, l.line_total AS total, l.cost_total AS cost, 1 AS cnt, 0 AS rqty, 0 AS ramt
        FROM sales.sale_lines l
        JOIN sales.sales s ON s.tenant_id = l.tenant_id AND s.business_date = l.business_date AND s.id = l.sale_id
       WHERE l.tenant_id = v_t AND l.business_date BETWEEN p_from AND p_to AND s.status = 'completed'
         AND l.variant_id IS NOT NULL
      UNION ALL
      SELECT r.business_date, r.location_id, rl.variant_id, NULL, NULL, 0, 0, 0, 0, 0, 0, 0, 0, rl.qty, rl.refund_amount
        FROM sales.sale_return_lines rl
        JOIN sales.sale_returns r ON r.tenant_id = rl.tenant_id AND r.id = rl.return_id
       WHERE rl.tenant_id = v_t AND r.business_date BETWEEN p_from AND p_to AND rl.variant_id IS NOT NULL) x
   GROUP BY x.business_date, x.location_id, x.variant_id;
  GET DIAGNOSTICS v_n = ROW_COUNT;

  DELETE FROM reporting.daily_tender_summary WHERE tenant_id = v_t AND business_date BETWEEN p_from AND p_to;
  INSERT INTO reporting.daily_tender_summary (tenant_id, business_date, location_id, tender_type_id, currency_code,
                                              payment_count, amount, amount_local)
  SELECT v_t, p.business_date, p.location_id, p.tender_type_id, p.currency_code, count(*), sum(p.amount),
         sum(p.amount_local - p.change_given)
    FROM sales.sale_payments p
    JOIN sales.sales s ON s.tenant_id = p.tenant_id AND s.business_date = p.business_date AND s.id = p.sale_id
   WHERE p.tenant_id = v_t AND p.business_date BETWEEN p_from AND p_to AND s.status = 'completed'
   GROUP BY 2, 3, 4, 5;
  RETURN v_n;
END $$;

CREATE FUNCTION reporting.snapshot_stock(p_date date DEFAULT current_date) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE v_n integer;
BEGIN
  DELETE FROM reporting.daily_stock_snapshot WHERE tenant_id = app.current_tenant_id() AND snapshot_date = p_date;
  INSERT INTO reporting.daily_stock_snapshot (tenant_id, snapshot_date, location_id, variant_id, on_hand, reserved,
                                              on_order, stock_value)
  SELECT tenant_id, p_date, location_id, variant_id, sum(on_hand), sum(reserved), sum(on_order),
         round(sum(on_hand * avg_cost), 4)
    FROM inventory.stock_balances
   WHERE tenant_id = app.current_tenant_id()
   GROUP BY tenant_id, location_id, variant_id;
  GET DIAGNOSTICS v_n = ROW_COUNT;
  RETURN v_n;
END $$;

-- Cron (as the table owner, e.g. app_owner): create next months' partitions
-- for every partitioned table in the application schemas.
CREATE FUNCTION app.run_partition_maintenance(p_months_ahead integer DEFAULT 3) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE r record; v_n integer := 0;
BEGIN
  FOR r IN SELECT c.oid::regclass AS tbl
             FROM pg_partitioned_table pt JOIN pg_class c ON c.oid = pt.partrelid
             JOIN pg_namespace n ON n.oid = c.relnamespace
            WHERE pt.partstrat = 'r' AND n.nspname IN ('inventory','sales','integration','audit')
              AND NOT c.relispartition
  LOOP
    v_n := v_n + app.ensure_monthly_partitions(r.tbl, p_months_ahead, 0);
  END LOOP;
  RETURN v_n;
END $$;

-- Retention: detach (not drop) monthly partitions entirely older than
-- p_keep_months so they can be archived to cold storage, then dropped.
CREATE FUNCTION app.detach_partitions_older_than(p_parent regclass, p_keep_months integer)
RETURNS SETOF text LANGUAGE plpgsql AS $$
DECLARE r record; v_cutoff date := (date_trunc('month', current_date) - make_interval(months => p_keep_months))::date;
BEGIN
  FOR r IN SELECT c.oid::regclass AS part, pg_get_expr(c.relpartbound, c.oid) AS bound
             FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
            WHERE i.inhparent = p_parent AND pg_get_expr(c.relpartbound, c.oid) <> 'DEFAULT'
  LOOP
    IF substring(r.bound FROM 'TO \(''([0-9-]+)')::date <= v_cutoff THEN
      EXECUTE format('ALTER TABLE %s DETACH PARTITION %s', p_parent, r.part);
      RETURN NEXT r.part::text;
    END IF;
  END LOOP;
END $$;
-- +goose StatementEnd

-- ---------------------------------------------------------- operational views --
-- Tenant tables whose primary key does not start with tenant_id, or FKs
-- between tenant tables that do not include tenant_id (both block Citus).
CREATE VIEW app.v_citus_readiness AS
WITH tenant_tables AS (
  SELECT c.oid, n.nspname, c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
   WHERE c.relkind IN ('r','p') AND NOT c.relispartition
     AND n.nspname IN ('platform','org','iam','finance','tax','catalog','pricing','inventory','crm','sales','purchasing',
                       'integration','audit','reporting','fnb')
     AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'tenant_id'))
SELECT t.nspname || '.' || t.relname AS table_name, 'primary key does not start with tenant_id' AS issue
  FROM tenant_tables t JOIN pg_constraint k ON k.conrelid = t.oid AND k.contype = 'p'
 WHERE (SELECT attname FROM pg_attribute WHERE attrelid = t.oid AND attnum = k.conkey[1]) <> 'tenant_id'
UNION ALL
SELECT t.nspname || '.' || t.relname, 'FK ' || f.conname || ' does not include tenant_id'
  FROM tenant_tables t JOIN pg_constraint f ON f.conrelid = t.oid AND f.contype = 'f'
 WHERE f.confrelid IN (SELECT oid FROM tenant_tables)
   AND NOT EXISTS (SELECT 1 FROM unnest(f.conkey) k JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = k
                    WHERE a.attname = 'tenant_id');

-- Tables with tenant_id but without row-level security.
CREATE VIEW app.v_rls_coverage AS
SELECT n.nspname || '.' || c.relname AS table_name, c.relrowsecurity AS rls_enabled,
       EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'tenant_id') AS has_tenant_id,
       (SELECT count(*) FROM pg_policy p WHERE p.polrelid = c.oid) AS policies
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE c.relkind IN ('r','p') AND NOT c.relispartition
   AND n.nspname IN ('ref','platform','org','iam','finance','tax','catalog','pricing','inventory','crm','sales',
                     'purchasing','integration','audit','reporting','fnb');

CREATE VIEW app.v_security_definer AS
SELECT n.nspname || '.' || p.proname AS function_name
  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
 WHERE p.prosecdef AND n.nspname NOT IN ('pg_catalog','information_schema');

CREATE VIEW app.v_data_dictionary AS
SELECT c.table_schema, c.table_name, obj_description((c.table_schema || '.' || c.table_name)::regclass, 'pg_class') AS table_comment,
       c.ordinal_position, c.column_name, c.data_type, c.is_nullable = 'YES' AS nullable, c.column_default,
       col_description((c.table_schema || '.' || c.table_name)::regclass, c.ordinal_position) AS column_comment
  FROM information_schema.columns c
  JOIN pg_class t ON t.relname = c.table_name
  JOIN pg_namespace n ON n.oid = t.relnamespace AND n.nspname = c.table_schema
 WHERE c.table_schema IN ('ref','platform','org','iam','finance','tax','catalog','pricing','inventory','crm','sales',
                          'purchasing','integration','audit','reporting','fnb')
   AND t.relkind IN ('r','p','v') AND NOT t.relispartition;
GRANT SELECT ON app.v_citus_readiness, app.v_rls_coverage, app.v_security_definer, app.v_data_dictionary
  TO app_user, app_readonly, app_platform;

COMMENT ON TABLE reporting.daily_sales_summary IS 'Per tenant x location x business date x variant; rebuilt by reporting.refresh_daily().';
COMMENT ON TABLE reporting.daily_tender_summary IS 'Per tenant x location x business date x tender; rebuilt by reporting.refresh_daily().';
COMMENT ON TABLE reporting.daily_stock_snapshot IS 'End-of-day stock per location x variant; written by reporting.snapshot_stock().';

-- +goose Down
DROP VIEW IF EXISTS app.v_data_dictionary, app.v_security_definer, app.v_rls_coverage, app.v_citus_readiness;
DROP FUNCTION IF EXISTS app.detach_partitions_older_than(regclass, integer);
DROP FUNCTION IF EXISTS app.run_partition_maintenance(integer);
DROP FUNCTION IF EXISTS reporting.snapshot_stock(date);
DROP FUNCTION IF EXISTS reporting.refresh_daily(date, date);
DROP TABLE IF EXISTS reporting.daily_stock_snapshot, reporting.daily_tender_summary, reporting.daily_sales_summary CASCADE;
DROP SCHEMA IF EXISTS reporting CASCADE;
