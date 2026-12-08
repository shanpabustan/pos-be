-- pgbench: ledger + balance upsert under contention (all clients hit one row).
--   pgbench -n -U app_user -d posmms -c 16 -j 4 -T 60 -f scripts/loadtest/post_movement.sql
-- Afterwards SUM(stock_movements.qty) must equal stock_balances.on_hand.
BEGIN;
SELECT set_config('app.tenant_id', 'aaaaaaaa-0000-7000-8000-000000000001', true),
       set_config('app.location_ids', '*', true);
SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000002',
  p_variant_id => '90000000-0000-7000-8000-000000000003', p_qty => 1, p_movement_type => 'receipt', p_unit_cost => 10);
COMMIT;
