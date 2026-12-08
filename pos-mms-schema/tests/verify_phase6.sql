-- =============================================================================
-- VERIFICATION SUITE — Phase 6 (reporting + hardening checks)
--   psql -U app_user -d posmms -f tests/verify_phase6.sql
-- Needs seed/01 + seed/02. Runs as app_user in one transaction, rolled back.
-- =============================================================================
\set ON_ERROR_STOP on
\set QUIET on
BEGIN;

CREATE FUNCTION pg_temp.ok(p_cond boolean, p_label text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  IF p_cond IS NOT TRUE THEN RAISE EXCEPTION 'FAIL  %', p_label; END IF;
  RAISE NOTICE 'PASS  %', p_label;
END $$;

SET LOCAL app.tenant_id    = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id      = 'c0000000-0000-7000-8000-000000000001';
SET LOCAL app.location_ids = '*';

-- some sales, a void and a return
SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000001', 0);
SELECT sales.post_sale(jsonb_build_object('client_txn_id', uuidv7(), 'terminal_id', '40000000-0000-7000-8000-000000000001',
  'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":3}]'::jsonb,
  'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":105}]'::jsonb)) AS s1 \gset
SELECT sales.post_sale(jsonb_build_object('client_txn_id', uuidv7(), 'terminal_id', '40000000-0000-7000-8000-000000000001',
  'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1},{"variant_id":"90000000-0000-7000-8000-000000000008","qty":1}]'::jsonb,
  'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000003","amount":130,"reference":"A1"}]'::jsonb)) AS s2 \gset
SELECT sales.post_sale(jsonb_build_object('client_txn_id', uuidv7(), 'terminal_id', '40000000-0000-7000-8000-000000000001',
  'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}]'::jsonb,
  'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":70}]'::jsonb)) AS s3 \gset
SELECT sales.void_sale((:'s3'::jsonb ->> 'sale_id')::uuid, (:'s3'::jsonb ->> 'business_date')::date, 'test');
SELECT sales.post_return(jsonb_build_object('client_txn_id', uuidv7(), 'terminal_id', '40000000-0000-7000-8000-000000000001',
  'original_sale_id', :'s1'::jsonb ->> 'sale_id', 'original_business_date', :'s1'::jsonb ->> 'business_date', 'reason', 'x',
  'lines', jsonb_build_array(jsonb_build_object('original_line_id',
      (SELECT id FROM sales.sale_lines WHERE sale_id = (:'s1'::jsonb ->> 'sale_id')::uuid), 'qty', 1)),
  'refunds', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":35}]'::jsonb));

\echo '--- Reporting'
SELECT reporting.refresh_daily(current_date - 1, current_date + 1);
SELECT pg_temp.ok(
  (SELECT sum(line_total) FROM reporting.daily_sales_summary)
    = (SELECT sum(l.line_total) FROM sales.sale_lines l JOIN sales.sales s ON s.id = l.sale_id AND s.business_date = l.business_date
        WHERE s.status = 'completed' AND l.variant_id IS NOT NULL)
  AND (SELECT qty FROM reporting.daily_sales_summary WHERE variant_id = '90000000-0000-7000-8000-000000000001') = 4
  AND (SELECT returned_qty FROM reporting.daily_sales_summary WHERE variant_id = '90000000-0000-7000-8000-000000000001') = 1,
  'T601 daily sales summary equals completed sale lines (voided excluded) and carries returns');
SELECT pg_temp.ok(
  (SELECT sum(amount_local) FROM reporting.daily_tender_summary) = (SELECT sum(total) FROM sales.sales WHERE status = 'completed')
  AND (SELECT count(*) FROM reporting.daily_tender_summary) = 2,
  'T602 daily tender summary reconciles to completed sales (cash + card)');
SELECT reporting.refresh_daily(current_date - 1, current_date + 1);
SELECT pg_temp.ok((SELECT sum(qty) FROM reporting.daily_sales_summary) = 5,
  'T603 refresh is idempotent (re-running does not double count)');
SELECT reporting.snapshot_stock();
SELECT pg_temp.ok(
  (SELECT sum(on_hand) FROM reporting.daily_stock_snapshot WHERE snapshot_date = current_date)
    = (SELECT sum(on_hand) FROM inventory.stock_balances)
  AND (SELECT sum(stock_value) FROM reporting.daily_stock_snapshot) > 0,
  'T604 stock snapshot equals the ledger balances, valued at average cost');

SET LOCAL app.location_ids = '{30000000-0000-7000-8000-000000000003}';
SELECT pg_temp.ok((SELECT count(*) FROM reporting.daily_sales_summary) = 0,
  'T605 reporting tables honour location scope (STORE_014 user sees no STORE_001 rows)');
SET LOCAL app.location_ids = '*';

\echo '--- Hardening checks'
SELECT pg_temp.ok(NOT EXISTS (SELECT 1 FROM app.v_citus_readiness),
  'T606 Citus readiness: every tenant table keys on tenant_id first; every FK includes tenant_id');
SELECT pg_temp.ok(NOT EXISTS (SELECT 1 FROM app.v_rls_coverage WHERE has_tenant_id AND (NOT rls_enabled OR policies = 0)),
  'T607 RLS coverage: every table with tenant_id has row-level security and a policy');
SELECT pg_temp.ok(NOT EXISTS (SELECT 1 FROM app.v_security_definer
                               WHERE split_part(function_name, '.', 1) IN ('app','org','iam','catalog','pricing','inventory',
                                     'sales','crm','purchasing','integration','audit','reporting','fnb','tax','finance','platform')),
  'T608 no SECURITY DEFINER functions in application schemas');
SELECT pg_temp.ok((SELECT count(*) FROM app.v_data_dictionary WHERE table_schema = 'sales') > 100,
  'T609 data dictionary view lists the schema');

\echo 'ALL TESTS PASSED'
ROLLBACK;
