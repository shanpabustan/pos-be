-- pgbench: one POS sale per transaction (cola x1, cash). Run as app_user:
--   pgbench -n -U app_user -d posmms -c 16 -j 4 -T 60 -f scripts/loadtest/post_sale.sql
-- Needs seed/01 + seed/02, enough cola stock, and an open cash session on POS-01
-- (set app.tenant_id, app.location_ids='*' and app.user_id first, then SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000001', 0);).
-- Note: every sale updates the terminal's fiscal counter row, so parallel
-- clients on ONE terminal serialise by design; spread clients across terminals
-- to measure throughput.
BEGIN;
SELECT set_config('app.tenant_id', 'aaaaaaaa-0000-7000-8000-000000000001', true),
       set_config('app.location_ids', '*', true);
SELECT sales.post_sale(jsonb_build_object(
  'client_txn_id', uuidv7(), 'terminal_id', '40000000-0000-7000-8000-000000000001',
  'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000002","qty":1,"unit_price":299}]'::jsonb,
  'is_offline', true,
  'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000003","amount":299,"reference":"LOAD"}]'::jsonb));
COMMIT;
