-- =============================================================================
-- VERIFICATION SUITE — Phase 7 (F&B)
--   psql -U app_user -d posmms -f tests/verify_phase7.sql
-- Needs seed/01 + seed/02. Runs as app_user in one transaction, rolled back.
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
      RAISE NOTICE 'PASS  %  (% %)', p_label, SQLSTATE, left(SQLERRM, 80);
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
CREATE FUNCTION pg_temp.reserved(p_var uuid) RETURNS numeric LANGUAGE sql AS $$
  SELECT COALESCE(sum(reserved), 0) FROM inventory.stock_balances
   WHERE location_id = '30000000-0000-7000-8000-000000000001' AND variant_id = p_var
$$;
CREATE FUNCTION pg_temp.oh(p_var uuid) RETURNS numeric LANGUAGE sql AS $$
  SELECT COALESCE(sum(on_hand), 0) FROM inventory.stock_balances
   WHERE location_id = '30000000-0000-7000-8000-000000000001' AND variant_id = p_var
$$;

SET LOCAL app.tenant_id    = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id      = 'c0000000-0000-7000-8000-000000000001';
SET LOCAL app.location_ids = '*';

SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000001', 0);
SELECT (fnb.open_order('{"table_id":"b6000000-0000-7000-8000-000000000011","covers":3,
          "terminal_id":"40000000-0000-7000-8000-000000000001",
          "server_membership_id":"d1000000-0000-7000-8000-000000000001"}')).id AS order_id \gset
SELECT pg_temp.ok((SELECT status = 'occupied' FROM fnb.tables WHERE code = 'T1'),
  'T701 opening a tab occupies the table');
SELECT pg_temp.expect_error($q$SELECT fnb.open_order('{"table_id":"b6000000-0000-7000-8000-000000000011"}')$q$,
  'P0001', 'T702 an occupied table cannot get a second tab');

SELECT pg_temp.oh('90000000-0000-7000-8000-000000000001') AS cola_before \gset
SELECT count(*) FROM fnb.add_items(:'order_id', '[
  {"variant_id":"90000000-0000-7000-8000-000000000008","qty":2,"modifiers":[{"modifier_option_id":"93000000-0000-7000-8000-000000000003"}]},
  {"variant_id":"90000000-0000-7000-8000-000000000001","qty":2},
  {"variant_id":"90000000-0000-7000-8000-000000000004","qty":1,"course":2}]');
SELECT pg_temp.ok(pg_temp.reserved('90000000-0000-7000-8000-000000000001') = 2
              AND pg_temp.oh('90000000-0000-7000-8000-000000000001') = :cola_before,
  'T703 stocked items are reserved while the tab is open (cola x2), not yet consumed');
SELECT pg_temp.ok((SELECT array_agg(s.code::text || ':' || v.sku::text ORDER BY i.line_no)
                     FROM fnb.order_items i JOIN fnb.kitchen_stations s ON s.id = i.station_id
                     JOIN catalog.product_variants v ON v.id = i.variant_id WHERE i.order_id = :'order_id')
                  = '{BAR:MILKTEA,BAR:COLA330,KITCHEN:BURGER}',
  'T704 items route by category: beverages (and sub-categories) to BAR, everything else to the default KITCHEN');

SELECT count(*) FROM fnb.fire(:'order_id', 1::smallint);
SELECT pg_temp.ok((SELECT count(*) FROM fnb.kitchen_tickets WHERE order_id = :'order_id') = 1
              AND (SELECT fire_status FROM fnb.order_items i JOIN catalog.product_variants v ON v.id = i.variant_id
                    WHERE i.order_id = :'order_id' AND v.sku = 'BURGER') = 'pending',
  'T705 firing course 1 sends only course-1 items (one BAR ticket); the burger waits');
SELECT count(*) FROM fnb.fire(:'order_id');
SELECT pg_temp.ok((SELECT count(*) FROM fnb.kitchen_tickets WHERE order_id = :'order_id') = 2
              AND (SELECT count(*) FROM integration.outbox_events WHERE event_type = 'fnb.ticket_fired') = 2,
  'T706 firing the rest creates the KITCHEN ticket; ticket events go to the outbox (kitchen displays)');
SELECT fnb.set_ticket_status(id, 'ready') FROM fnb.kitchen_tickets WHERE order_id = :'order_id';
SELECT pg_temp.ok(NOT EXISTS (SELECT 1 FROM fnb.order_items WHERE order_id = :'order_id' AND fire_status NOT IN ('ready','voided')),
  'T707 marking tickets ready marks their items ready');

SELECT fnb.void_item(i.id, 'guest changed mind') FROM fnb.order_items i JOIN catalog.product_variants v ON v.id = i.variant_id
 WHERE i.order_id = :'order_id' AND v.sku = 'COLA330';
SELECT pg_temp.ok(pg_temp.reserved('90000000-0000-7000-8000-000000000001') = 0,
  'T708 voiding an item releases its stock reservation');

SELECT fnb.close_order(:'order_id', '{"client_txn_id":"c7000000-0000-7000-8000-000000000001",
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":400}]}') AS paid \gset
SELECT pg_temp.ok((SELECT total = 340 AND change_total = 60 FROM sales.sales WHERE id = (:'paid'::jsonb ->> 'sale_id')::uuid)
              AND (SELECT status = 'paid' AND sale_id IS NOT NULL FROM fnb.orders WHERE id = :'order_id')
              AND (SELECT status = 'cleaning' FROM fnb.tables WHERE code = 'T1')
              AND pg_temp.oh('90000000-0000-7000-8000-000000000001') = :cola_before,
  'T709 paying the tab posts one sale (2 x 95 milk tea + 2 x 15 pearls + 120 burger = 340), frees the table; voided cola not billed');
SELECT pg_temp.ok((SELECT count(*) FROM inventory.stock_movements WHERE source_doc_id = (:'paid'::jsonb ->> 'sale_id')::uuid) = 4
              AND NOT EXISTS (SELECT 1 FROM inventory.stock_reservations WHERE source_doc_id = :'order_id' AND status = 'active'),
  'T710 the sale consumes tea leaves, pearls, bun and patty; no reservation is left open');

\echo '--- Reservations'
INSERT INTO fnb.reservations (tenant_id, location_id, table_id, guest_name, party_size, reserved_for) VALUES
  (app.current_tenant_id(), '30000000-0000-7000-8000-000000000001', 'b6000000-0000-7000-8000-000000000012', 'Reyes', 2, date_trunc('hour', now()) + interval '1 day 19 hours');
SELECT pg_temp.expect_error($q$INSERT INTO fnb.reservations (tenant_id, location_id, table_id, guest_name, party_size, reserved_for)
  VALUES (app.current_tenant_id(), '30000000-0000-7000-8000-000000000001', 'b6000000-0000-7000-8000-000000000012', 'Cruz', 2,
          date_trunc('hour', now()) + interval '1 day 20 hours')$q$,
  '23P01', 'T711 a table cannot be double-booked (overlapping 90-minute slots)');
SELECT fnb.seat_reservation(id) FROM fnb.reservations WHERE guest_name = 'Reyes';
SELECT pg_temp.ok((SELECT status = 'seated' AND order_id IS NOT NULL FROM fnb.reservations WHERE guest_name = 'Reyes')
              AND (SELECT status = 'occupied' FROM fnb.tables WHERE code = 'T2'),
  'T712 seating a reservation opens the tab on its table');
SELECT fnb.cancel_order(order_id, 'walked out') FROM fnb.reservations WHERE guest_name = 'Reyes';
SELECT pg_temp.ok((SELECT status = 'available' FROM fnb.tables WHERE code = 'T2'),
  'T713 cancelling a tab frees the table');

SET LOCAL app.location_ids = '{30000000-0000-7000-8000-000000000003}';
SELECT pg_temp.ok((SELECT count(*) FROM fnb.orders) = 0 AND (SELECT count(*) FROM fnb.tables) = 0,
  'T714 F&B data is location-scoped (a STORE_014 user sees nothing of STORE_001)');

\echo 'ALL TESTS PASSED'
ROLLBACK;
