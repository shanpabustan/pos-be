-- =============================================================================
-- VERIFICATION SUITE — Phase 2 (inventory)
--   psql -U app_user -d posmms -f tests/verify_phase2.sql
-- Runs as app_user in one transaction and rolls back.
-- =============================================================================
\set ON_ERROR_STOP on
\set QUIET on
BEGIN;

CREATE FUNCTION pg_temp.expect_error(p_sql text, p_state text, p_label text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  BEGIN
    EXECUTE p_sql;
  EXCEPTION WHEN OTHERS THEN
    IF SQLSTATE = p_state THEN
      RAISE NOTICE 'PASS  %  (% %)', p_label, SQLSTATE, left(SQLERRM, 70);
      RETURN;
    END IF;
    RAISE EXCEPTION 'FAIL  %: expected SQLSTATE %, got % (%)', p_label, p_state, SQLSTATE, SQLERRM;
  END;
  RAISE EXCEPTION 'FAIL  %: statement succeeded but should have failed', p_label;
END $$;

CREATE FUNCTION pg_temp.ok(p_cond boolean, p_label text) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
  IF p_cond IS NOT TRUE THEN RAISE EXCEPTION 'FAIL  %', p_label; END IF;
  RAISE NOTICE 'PASS  %', p_label;
END $$;

-- on_hand of a variant at a location (all lots)
CREATE FUNCTION pg_temp.oh(p_loc uuid, p_var uuid) RETURNS numeric LANGUAGE sql AS $$
  SELECT COALESCE(sum(on_hand), 0) FROM inventory.stock_balances WHERE location_id = p_loc AND variant_id = p_var
$$;

SET LOCAL app.tenant_id = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id   = 'c0000000-0000-7000-8000-000000000001';

-- Fixtures ------------------------------------------------------------------
\set WH    '''30000000-0000-7000-8000-000000000002'''
\set S001  '''30000000-0000-7000-8000-000000000001'''
\set S014  '''30000000-0000-7000-8000-000000000003'''
\set TEE   '''e0000000-0000-7000-8000-0000000000a2'''
\set COLA  '''e0000000-0000-7000-8000-0000000000b2'''

-- Test-only products, so the suite does not depend on seeded stock.
INSERT INTO catalog.products (tenant_id, id, owner_org_unit_id, code, name, tracking_mode, base_uom_id, tax_category_id) VALUES
  (app.current_tenant_id(), 'e0000000-0000-7000-8000-0000000000a1', '10000000-0000-7000-8000-000000000001',
   'T2_TEE', 'Test tee', 'none', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002'),
  (app.current_tenant_id(), 'e0000000-0000-7000-8000-0000000000b1', '10000000-0000-7000-8000-000000000001',
   'T2_COLA', 'Test cola', 'lot', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002');
INSERT INTO catalog.product_variants (tenant_id, id, product_id, sku, is_default) VALUES
  (app.current_tenant_id(), :TEE,  'e0000000-0000-7000-8000-0000000000a1', 'T2_TEE', true),
  (app.current_tenant_id(), :COLA, 'e0000000-0000-7000-8000-0000000000b1', 'T2_COLA', true);

\echo '--- Location scope fails closed'
SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000002',
       p_variant_id => 'e0000000-0000-7000-8000-0000000000a2', p_qty => 1, p_movement_type => 'receipt', p_unit_cost => 1)$q$,
  '42501', 'T200 no app.location_ids => cannot write stock (restrictive RLS)');

SET LOCAL app.location_ids = '*';

INSERT INTO inventory.reason_codes (tenant_id, id, code, name, direction) VALUES
  (app.current_tenant_id(), 'e1000000-0000-7000-8000-000000000001', 'T2_DAMAGE', 'Damaged', 'out'),
  (app.current_tenant_id(), 'e1000000-0000-7000-8000-000000000002', 'T2_FOUND',  'Found',   'in');

\echo '--- Ledger, cost, negative stock'
SELECT inventory.post_movement(p_location_id => :WH, p_variant_id => :TEE, p_qty => 10,
         p_movement_type => 'receipt', p_unit_cost => 100);
SELECT inventory.post_movement(p_location_id => :WH, p_variant_id => :TEE, p_qty => 10,
         p_movement_type => 'receipt', p_unit_cost => 130);
SELECT pg_temp.ok((SELECT avg_cost FROM inventory.stock_balances
                    WHERE location_id = :WH AND variant_id = :TEE AND lot_id IS NULL) = 115
              AND pg_temp.oh(:WH, :TEE) = 20,
  'T201 moving average after receipts at 100 and 130 = 115');

SELECT inventory.post_movement(p_location_id => :WH, p_variant_id => :TEE, p_qty => -4, p_movement_type => 'sale');
SELECT pg_temp.ok((SELECT unit_cost FROM inventory.stock_movements
                    WHERE location_id = :WH AND variant_id = :TEE AND movement_type = 'sale') = 115
              AND (SELECT avg_cost FROM inventory.stock_balances WHERE location_id = :WH AND variant_id = :TEE) = 115,
  'T202 outbound uses average cost and does not change it');

SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000002',
       p_variant_id => 'e0000000-0000-7000-8000-0000000000a2', p_qty => 3, p_movement_type => 'sale')$q$,
  'P0001', 'T203 movement type direction enforced (sale must be negative)');

UPDATE platform.tenant_settings SET value = 'false' WHERE key = 'inventory.allow_negative_stock';
SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000002',
       p_variant_id => 'e0000000-0000-7000-8000-0000000000a2', p_qty => -100, p_movement_type => 'sale')$q$,
  'P0001', 'T204 negative stock blocked when inventory.allow_negative_stock = false');
UPDATE platform.tenant_settings SET value = 'true' WHERE key = 'inventory.allow_negative_stock';
SELECT inventory.post_movement(p_location_id => :S014, p_variant_id => :TEE, p_qty => -1, p_movement_type => 'sale');
SELECT pg_temp.ok(pg_temp.oh(:S014, :TEE) = -1, 'T205 negative stock allowed when setting = true');

SELECT pg_temp.expect_error(
  $q$UPDATE inventory.stock_movements SET qty = 999$q$, '42501', 'T206 app_user cannot UPDATE stock_movements');
SELECT pg_temp.expect_error(
  $q$DELETE FROM inventory.stock_movements$q$, '42501', 'T207 app_user cannot DELETE stock_movements');

\echo '--- Serials'
INSERT INTO catalog.products (tenant_id, id, owner_org_unit_id, code, name, tracking_mode, base_uom_id, tax_category_id) VALUES
  (app.current_tenant_id(), 'e2000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001',
   'PHONE', 'Phone', 'serial', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002');
INSERT INTO catalog.product_variants (tenant_id, id, product_id, sku, is_default) VALUES
  (app.current_tenant_id(), 'e2000000-0000-7000-8000-000000000002', 'e2000000-0000-7000-8000-000000000001', 'PHONE', true);
INSERT INTO inventory.serial_numbers (tenant_id, id, variant_id, serial_no) VALUES
  (app.current_tenant_id(), 'e2000000-0000-7000-8000-000000000003', 'e2000000-0000-7000-8000-000000000002', 'SN-001');
SELECT inventory.post_movement(p_location_id => :S001, p_variant_id => 'e2000000-0000-7000-8000-000000000002',
         p_qty => 1, p_movement_type => 'receipt', p_unit_cost => 9000, p_serial_id => 'e2000000-0000-7000-8000-000000000003');
SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000001',
       p_variant_id => 'e2000000-0000-7000-8000-000000000002', p_qty => 2, p_movement_type => 'receipt',
       p_serial_id => 'e2000000-0000-7000-8000-000000000003')$q$,
  'P0001', 'T208 serial movement qty must be +/-1');
SELECT inventory.post_movement(p_location_id => :S001, p_variant_id => 'e2000000-0000-7000-8000-000000000002',
         p_qty => -1, p_movement_type => 'sale', p_serial_id => 'e2000000-0000-7000-8000-000000000003');
SELECT pg_temp.ok((SELECT status = 'sold' AND current_location_id IS NULL FROM inventory.serial_numbers
                    WHERE id = 'e2000000-0000-7000-8000-000000000003'),
  'T209 serial status follows movements (sold, no location)');
SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000001',
       p_variant_id => 'e2000000-0000-7000-8000-000000000002', p_qty => -1, p_movement_type => 'sale',
       p_serial_id => 'e2000000-0000-7000-8000-000000000003')$q$,
  'P0001', 'T210 a serial cannot be sold twice');

\echo '--- Adjustments'
INSERT INTO inventory.stock_adjustments (tenant_id, id, location_id, reason_code_id) VALUES
  (app.current_tenant_id(), 'e3000000-0000-7000-8000-000000000001', :WH, 'e1000000-0000-7000-8000-000000000001');
INSERT INTO inventory.stock_adjustment_lines (tenant_id, adjustment_id, line_no, variant_id, qty) VALUES
  (app.current_tenant_id(), 'e3000000-0000-7000-8000-000000000001', 1, :TEE, -2);
SELECT inventory.post_adjustment('e3000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok(pg_temp.oh(:WH, :TEE) = 14, 'T211 posted adjustment moves stock (16 - 2 = 14)');
SELECT pg_temp.expect_error(
  $q$UPDATE inventory.stock_adjustments SET notes = 'x' WHERE id = 'e3000000-0000-7000-8000-000000000001'$q$,
  'P0001', 'T212 posted documents are read-only');
SELECT pg_temp.expect_error(
  $q$INSERT INTO inventory.stock_adjustment_lines (tenant_id, adjustment_id, line_no, variant_id, qty)
     VALUES (app.current_tenant_id(), 'e3000000-0000-7000-8000-000000000001', 2, 'e0000000-0000-7000-8000-0000000000a2', 1)$q$,
  'P0001', 'T213 lines of a posted document cannot be added');
SELECT inventory.reverse_adjustment('e3000000-0000-7000-8000-000000000001', 'entered by mistake');
SELECT pg_temp.ok(pg_temp.oh(:WH, :TEE) = 16
              AND (SELECT status FROM inventory.stock_adjustments WHERE id = 'e3000000-0000-7000-8000-000000000001') = 'reversed',
  'T214 reversal restores stock and marks the adjustment reversed');
INSERT INTO inventory.stock_adjustments (tenant_id, id, location_id, reason_code_id) VALUES
  (app.current_tenant_id(), 'e3000000-0000-7000-8000-000000000002', :WH, 'e1000000-0000-7000-8000-000000000001');
INSERT INTO inventory.stock_adjustment_lines (tenant_id, adjustment_id, line_no, variant_id, qty) VALUES
  (app.current_tenant_id(), 'e3000000-0000-7000-8000-000000000002', 1, :TEE, 5);
SELECT pg_temp.expect_error($q$SELECT inventory.post_adjustment('e3000000-0000-7000-8000-000000000002')$q$,
  'P0001', 'T215 reason code direction enforced (DAMAGE is out-only)');

\echo '--- Transfers'
INSERT INTO inventory.stock_transfers (tenant_id, id, source_location_id, dest_location_id) VALUES
  (app.current_tenant_id(), 'e4000000-0000-7000-8000-000000000001', :WH, :S001);
INSERT INTO inventory.stock_transfer_lines (tenant_id, id, transfer_id, line_no, variant_id, qty_requested) VALUES
  (app.current_tenant_id(), 'e4000000-0000-7000-8000-000000000002', 'e4000000-0000-7000-8000-000000000001', 1, :TEE, 10);
SELECT inventory.ship_transfer('e4000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok(pg_temp.oh(:WH, :TEE) = 6
              AND pg_temp.oh((SELECT transit_location_id FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000001'), :TEE) = 10
              AND (SELECT location_type FROM org.locations l JOIN inventory.stock_transfers t ON t.transit_location_id = l.id
                    WHERE t.id = 'e4000000-0000-7000-8000-000000000001') = 'virtual_transit',
  'T216 shipping moves stock source -> in-transit location (auto-created)');
SELECT inventory.receive_transfer('e4000000-0000-7000-8000-000000000001',
         '[{"line_id":"e4000000-0000-7000-8000-000000000002","qty":6}]');
SELECT pg_temp.ok(pg_temp.oh(:S001, :TEE) = 6
              AND pg_temp.oh((SELECT transit_location_id FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000001'), :TEE) = 4
              AND (SELECT status FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000001') = 'partially_received',
  'T217 partial receipt leaves the remainder in transit');
SELECT pg_temp.expect_error(
  $q$SELECT inventory.receive_transfer('e4000000-0000-7000-8000-000000000001',
       '[{"line_id":"e4000000-0000-7000-8000-000000000002","qty":5}]')$q$,
  'P0001', 'T218 cannot receive more than is in transit');
SELECT inventory.receive_transfer('e4000000-0000-7000-8000-000000000001', '[]', true);
SELECT pg_temp.ok(pg_temp.oh((SELECT transit_location_id FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000001'), :TEE) = 0
              AND (SELECT qty_variance FROM inventory.stock_transfer_lines WHERE id = 'e4000000-0000-7000-8000-000000000002') = 4
              AND (SELECT status FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000001') = 'received',
  'T219 closing a transfer writes the shortfall off as variance');
INSERT INTO inventory.stock_transfers (tenant_id, id, source_location_id, dest_location_id) VALUES
  (app.current_tenant_id(), 'e4000000-0000-7000-8000-000000000003', :WH, :S014);
SELECT pg_temp.ok((SELECT is_intercompany FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000003')
              AND NOT (SELECT is_intercompany FROM inventory.stock_transfers WHERE id = 'e4000000-0000-7000-8000-000000000001'),
  'T220 is_intercompany computed from the legal entities');

\echo '--- Counts'
INSERT INTO inventory.stock_counts (tenant_id, id, location_id, count_type) VALUES
  (app.current_tenant_id(), 'e5000000-0000-7000-8000-000000000001', :S001, 'spot');
INSERT INTO inventory.stock_count_lines (tenant_id, id, count_id, variant_id) VALUES
  (app.current_tenant_id(), 'e5000000-0000-7000-8000-000000000002', 'e5000000-0000-7000-8000-000000000001', :TEE);
SELECT inventory.start_count('e5000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok((SELECT system_qty FROM inventory.stock_count_lines WHERE id = 'e5000000-0000-7000-8000-000000000002') = 6,
  'T221 start_count freezes the system quantity');
-- a sale happens while counting
SELECT inventory.post_movement(p_location_id => :S001, p_variant_id => :TEE, p_qty => -2, p_movement_type => 'sale');
UPDATE inventory.stock_count_lines SET counted_qty = 5 WHERE id = 'e5000000-0000-7000-8000-000000000002';
SELECT inventory.post_count('e5000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok((SELECT variance FROM inventory.stock_count_lines WHERE id = 'e5000000-0000-7000-8000-000000000002') = -1
              AND pg_temp.oh(:S001, :TEE) = 3,
  'T222 count variance (-1) posted; the sale after snapshot is preserved (6 - 2 - 1 = 3)');

\echo '--- Lots, FEFO'
INSERT INTO inventory.stock_lots (tenant_id, id, variant_id, lot_no, expiry_date, unit_cost, status) VALUES
  (app.current_tenant_id(), 'e6000000-0000-7000-8000-000000000001', :COLA, 'L-30D', current_date + 30, 20, 'active'),
  (app.current_tenant_id(), 'e6000000-0000-7000-8000-000000000002', :COLA, 'L-10D', current_date + 10, 22, 'active'),
  (app.current_tenant_id(), 'e6000000-0000-7000-8000-000000000003', :COLA, 'L-EXP', current_date - 1,  18, 'active'),
  (app.current_tenant_id(), 'e6000000-0000-7000-8000-000000000004', :COLA, 'L-QUA', current_date + 5,  19, 'quarantine');
SELECT inventory.post_movement(p_location_id => :S001, p_variant_id => :COLA, p_qty => 5,
         p_movement_type => 'receipt', p_lot_id => id)
  FROM inventory.stock_lots WHERE variant_id = :COLA AND lot_no IN ('L-30D','L-10D','L-EXP','L-QUA');
SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000001',
       p_variant_id => 'e0000000-0000-7000-8000-0000000000b2', p_qty => 1, p_movement_type => 'receipt')$q$,
  'P0001', 'T223 lot-tracked variant requires a lot');
SELECT pg_temp.ok((SELECT array_agg(lot_no::text || ':' || qty::int ORDER BY expiry_date)
                     FROM inventory.fefo_allocate(:S001, :COLA, 7)) = '{L-10D:5,L-30D:2}',
  'T224 FEFO picks earliest expiry first, skips expired and quarantined lots');
SELECT count(*) FROM inventory.post_movement_fefo(:S001, :COLA, -7, 'sale');
SELECT pg_temp.ok((SELECT on_hand FROM inventory.stock_balances WHERE location_id = :S001 AND lot_id = 'e6000000-0000-7000-8000-000000000002') = 0
              AND (SELECT on_hand FROM inventory.stock_balances WHERE location_id = :S001 AND lot_id = 'e6000000-0000-7000-8000-000000000001') = 3
              AND (SELECT sum(total_cost) FROM inventory.stock_movements WHERE location_id = :S001 AND variant_id = :COLA AND movement_type = 'sale') = -150,
  'T225 FEFO sale splits across lots at lot cost (5x22 + 2x20 = 150)');
SELECT pg_temp.expect_error(
  $q$SELECT * FROM inventory.post_movement_fefo('30000000-0000-7000-8000-000000000001',
       'e0000000-0000-7000-8000-0000000000b2', -50, 'sale')$q$,
  'P0001', 'T226 lot stock never goes negative (even with negative stock allowed)');
SELECT pg_temp.ok((SELECT count(*) FROM inventory.v_expiring_lots
                    WHERE location_id = :S001 AND variant_id = :COLA AND days_to_expiry < 0) = 1,
  'T227 v_expiring_lots shows the expired lot');

\echo '--- Ledger = balance'
SELECT pg_temp.ok(NOT EXISTS (
  SELECT 1 FROM (SELECT location_id, variant_id, lot_id, sum(qty) AS q FROM inventory.stock_movements
                  GROUP BY 1, 2, 3) m
  FULL JOIN inventory.stock_balances b
         ON b.location_id = m.location_id AND b.variant_id = m.variant_id AND b.lot_id IS NOT DISTINCT FROM m.lot_id
   WHERE COALESCE(m.q, 0) <> COALESCE(b.on_hand, 0)),
  'T228 SUM(movements.qty) = stock_balances.on_hand for every key');

\echo '--- Reservations'
SELECT inventory.reserve_stock(:S001, :TEE, 2, now() + interval '1 hour', 'ecommerce_order', uuidv7());
SELECT pg_temp.ok((SELECT sum(reserved) FROM inventory.stock_balances WHERE location_id = :S001 AND variant_id = :TEE) = 2
              AND (SELECT sum(available) FROM inventory.stock_balances WHERE location_id = :S001 AND variant_id = :TEE) = 1,
  'T229 reservation maintains reserved / available');
SELECT inventory.release_reservation(id, 'released') FROM inventory.stock_reservations WHERE location_id = :S001;
SELECT pg_temp.ok((SELECT sum(reserved) FROM inventory.stock_balances WHERE location_id = :S001 AND variant_id = :TEE) = 0,
  'T230 releasing a reservation frees the stock');

\echo '--- Replenishment'
INSERT INTO inventory.replenishment_rules (tenant_id, org_unit_id, variant_id, reorder_point, max_qty) VALUES
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000003', :TEE, 5, 20),   -- region NCR
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000005', :TEE, 2, 8);    -- STORE_001 node
SELECT pg_temp.ok((SELECT reorder_point FROM inventory.effective_replenishment(:S001, :TEE)) = 2
              AND (SELECT reorder_point FROM inventory.effective_replenishment(:WH, :TEE)) = 5,
  'T231 replenishment rule: nearest org node wins');
SELECT pg_temp.ok((SELECT NOT needs_order FROM inventory.replenishment_status(:WH) WHERE variant_id = :TEE),
  'T232 WH position 6 > reorder point 5: no order');
SELECT inventory.post_movement(p_location_id => :WH, p_variant_id => :TEE, p_qty => -2, p_movement_type => 'sale');
SELECT pg_temp.ok((SELECT needs_order AND suggested_qty = 16 FROM inventory.replenishment_status(:WH) WHERE variant_id = :TEE),
  'T233 WH position 4 <= 5: suggest max_qty - position = 20 - 4 = 16');

\echo '--- Location-scope RLS'
SET LOCAL app.location_ids = '{30000000-0000-7000-8000-000000000003}';   -- STORE_014 only
SELECT pg_temp.ok((SELECT count(*) FROM inventory.stock_balances WHERE location_id = :S001) = 0
              AND (SELECT count(*) FROM inventory.stock_balances WHERE location_id = :S014) > 0
              AND (SELECT count(*) FROM inventory.stock_movements WHERE location_id = :S001) = 0,
  'T234 a STORE_014-scoped session cannot see STORE_001 stock');
SELECT pg_temp.expect_error(
  $q$SELECT inventory.post_movement(p_location_id => '30000000-0000-7000-8000-000000000001',
       p_variant_id => 'e0000000-0000-7000-8000-0000000000a2', p_qty => 1, p_movement_type => 'receipt', p_unit_cost => 1)$q$,
  '42501', 'T235 ... nor post stock there');
SET LOCAL app.location_ids = '*';

\echo '--- Partitions'
SELECT pg_temp.ok((SELECT count(*) FROM pg_inherits WHERE inhparent = 'inventory.stock_movements'::regclass) >= 6,
  'T236 stock_movements has monthly partitions (1 back + current + 3 ahead) and a default');

\echo 'ALL TESTS PASSED'
ROLLBACK;
