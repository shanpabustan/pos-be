-- =============================================================================
-- VERIFICATION SUITE — Phase 4 (purchasing, inter-company, loyalty, stored value)
--   psql -U app_user -d posmms -f tests/verify_phase4.sql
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
CREATE TEMP TABLE ctx (k text PRIMARY KEY, v jsonb);
CREATE FUNCTION pg_temp.put(p_k text, p_v jsonb) RETURNS jsonb LANGUAGE sql AS $$
  INSERT INTO ctx VALUES (p_k, p_v) ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v RETURNING v
$$;
CREATE FUNCTION pg_temp.get(p_k text) RETURNS jsonb LANGUAGE sql AS $$ SELECT v FROM ctx WHERE k = p_k $$;
CREATE FUNCTION pg_temp.bal(p_loc uuid, p_var uuid) RETURNS inventory.stock_balances LANGUAGE sql AS $$
  SELECT * FROM inventory.stock_balances WHERE location_id = p_loc AND variant_id = p_var AND lot_id IS NULL
$$;
CREATE FUNCTION pg_temp.sale(p jsonb) RETURNS jsonb LANGUAGE sql AS $$
  SELECT sales.post_sale(jsonb_build_object('terminal_id', '40000000-0000-7000-8000-000000000001',
                                            'cashier_membership_id', 'd1000000-0000-7000-8000-000000000001') || p)
$$;
CREATE FUNCTION pg_temp.points() RETURNS numeric LANGUAGE sql AS $$
  SELECT points_balance FROM crm.loyalty_accounts WHERE customer_id = 'b2000000-0000-7000-8000-000000000002'
$$;

SET LOCAL app.tenant_id    = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id      = 'c0000000-0000-7000-8000-000000000001';
SET LOCAL app.location_ids = '*';

-- WH = 3..02, S001 = 3..01, S014 = 3..03; TEE_RED = 9..02, TEE_BLU = 9..03, COLA = 9..01
INSERT INTO purchasing.suppliers (tenant_id, id, owner_org_unit_id, code, name, currency_code, lead_time_days) VALUES
  (app.current_tenant_id(), 'f1000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'SUP-TEX', 'Textile Co', 'PHP', 5),
  (app.current_tenant_id(), 'f1000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000001', 'SUP-BEV', 'Beverage Co', 'PHP', 2);
INSERT INTO purchasing.supplier_items (tenant_id, supplier_id, variant_id, purchase_uom_id, cost, currency_code, moq, pack_multiple, is_preferred) VALUES
  (app.current_tenant_id(), 'f1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000002', '60000000-0000-7000-8000-000000000001', 120, 'PHP', 24, 12, true),
  (app.current_tenant_id(), 'f1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000003', '60000000-0000-7000-8000-000000000001', 100, 'PHP', 1, 1, true),
  (app.current_tenant_id(), 'f1000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000004', 600, 'PHP', 1, 1, true);

\echo '--- Purchase order lifecycle'
INSERT INTO purchasing.purchase_orders (tenant_id, id, ship_to_location_id, supplier_id, currency_code) VALUES
  (app.current_tenant_id(), 'f2000000-0000-7000-8000-000000000001', '30000000-0000-7000-8000-000000000002', 'f1000000-0000-7000-8000-000000000001', 'PHP');
INSERT INTO purchasing.purchase_order_lines (tenant_id, id, po_id, line_no, variant_id, uom_id, qty_ordered, unit_cost) VALUES
  (app.current_tenant_id(), 'f2000000-0000-7000-8000-000000000002', 'f2000000-0000-7000-8000-000000000001', 1,
   '90000000-0000-7000-8000-000000000003', '60000000-0000-7000-8000-000000000001', 10, 100);
SELECT pg_temp.put('onord0', to_jsonb((pg_temp.bal('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003')).on_order));
SELECT purchasing.po_transition('f2000000-0000-7000-8000-000000000001', 'approve');
SELECT pg_temp.ok((pg_temp.bal('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003')).on_order = 10
              AND (SELECT legal_entity_id = '20000000-0000-7000-8000-000000000001' AND subtotal = 1000 AND status = 'approved'
                     FROM purchasing.purchase_orders WHERE id = 'f2000000-0000-7000-8000-000000000001'),
  'T401 approving a PO puts the open quantity on order (legal entity derived, subtotal 1000)');

INSERT INTO purchasing.goods_receipts (tenant_id, id, po_id, location_id, supplier_id, currency_code) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000001', 'f2000000-0000-7000-8000-000000000001',
   '30000000-0000-7000-8000-000000000002', 'f1000000-0000-7000-8000-000000000001', 'PHP');
INSERT INTO purchasing.goods_receipt_lines (tenant_id, receipt_id, line_no, po_line_id, variant_id, uom_id, qty, unit_cost) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000001', 1, 'f2000000-0000-7000-8000-000000000002',
   '90000000-0000-7000-8000-000000000003', '60000000-0000-7000-8000-000000000001', 4, 100);
SELECT purchasing.post_goods_receipt('f3000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok((SELECT status = 'partially_received' FROM purchasing.purchase_orders WHERE id = 'f2000000-0000-7000-8000-000000000001')
              AND (pg_temp.bal('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003')).on_order = 6
              AND (pg_temp.bal('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003')).avg_cost = round((200 * 140 + 4 * 100) / 204.0, 4)
              AND (SELECT doc_no LIKE 'GRN-%' FROM purchasing.goods_receipts WHERE id = 'f3000000-0000-7000-8000-000000000001'),
  'T402 partial receipt: PO partially_received, on_order 10 -> 6, average cost re-weighted');

INSERT INTO purchasing.goods_receipts (tenant_id, id, po_id, location_id, supplier_id, currency_code) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000002', 'f2000000-0000-7000-8000-000000000001',
   '30000000-0000-7000-8000-000000000002', 'f1000000-0000-7000-8000-000000000001', 'PHP');
INSERT INTO purchasing.goods_receipt_lines (tenant_id, receipt_id, line_no, po_line_id, variant_id, uom_id, qty, unit_cost) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000002', 1, 'f2000000-0000-7000-8000-000000000002',
   '90000000-0000-7000-8000-000000000003', '60000000-0000-7000-8000-000000000001', 6, 130);
SELECT purchasing.post_goods_receipt('f3000000-0000-7000-8000-000000000002');
SELECT pg_temp.ok((SELECT status = 'received' FROM purchasing.purchase_orders WHERE id = 'f2000000-0000-7000-8000-000000000001')
              AND (pg_temp.bal('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003')).on_order = 0
              AND (SELECT qty_received FROM purchasing.purchase_order_lines WHERE id = 'f2000000-0000-7000-8000-000000000002') = 10,
  'T403 receiving the rest closes the quantity: PO received, on_order 0');
SELECT pg_temp.expect_error($q$UPDATE purchasing.purchase_order_lines SET unit_cost = 1 WHERE id = 'f2000000-0000-7000-8000-000000000002'$q$,
  'P0001', 'T404 lines of an approved PO are read-only');

-- case-unit receipt of a lot-tracked item
INSERT INTO purchasing.goods_receipts (tenant_id, id, location_id, supplier_id, currency_code) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000003', '30000000-0000-7000-8000-000000000001', 'f1000000-0000-7000-8000-000000000002', 'PHP');
INSERT INTO purchasing.goods_receipt_lines (tenant_id, receipt_id, line_no, variant_id, uom_id, qty, unit_cost, landed_cost, lot_no, expiry_date) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000003', 1, '90000000-0000-7000-8000-000000000001',
   '60000000-0000-7000-8000-000000000004', 2, 600, 24, 'COLA-NEW', current_date + 90);
SELECT purchasing.post_goods_receipt('f3000000-0000-7000-8000-000000000003');
SELECT pg_temp.ok((SELECT b.on_hand = 48 AND b.avg_cost = 26 AND l.supplier_id = 'f1000000-0000-7000-8000-000000000002'
                     FROM inventory.stock_balances b JOIN inventory.stock_lots l ON l.id = b.lot_id
                    WHERE b.location_id = '30000000-0000-7000-8000-000000000001' AND l.lot_no = 'COLA-NEW'),
  'T405 standalone receipt in cases: 2 x 24 = 48 cans, lot created, landed cost (600 + 24) / 24 = 26 per can');
INSERT INTO purchasing.goods_receipts (tenant_id, id, location_id, supplier_id, currency_code) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000004', '30000000-0000-7000-8000-000000000001', 'f1000000-0000-7000-8000-000000000002', 'PHP');
INSERT INTO purchasing.goods_receipt_lines (tenant_id, receipt_id, line_no, variant_id, uom_id, qty, unit_cost) VALUES
  (app.current_tenant_id(), 'f3000000-0000-7000-8000-000000000004', 1, '90000000-0000-7000-8000-000000000001',
   '60000000-0000-7000-8000-000000000004', 1, 600);
SELECT pg_temp.expect_error($q$SELECT purchasing.post_goods_receipt('f3000000-0000-7000-8000-000000000004')$q$,
  'P0001', 'T406 lot-tracked receipts need a lot number');

\echo '--- Supplier return'
INSERT INTO purchasing.supplier_returns (tenant_id, id, supplier_id, location_id, reason) VALUES
  (app.current_tenant_id(), 'f4000000-0000-7000-8000-000000000001', 'f1000000-0000-7000-8000-000000000001', '30000000-0000-7000-8000-000000000002', 'defective');
INSERT INTO purchasing.supplier_return_lines (tenant_id, return_id, line_no, variant_id, qty) VALUES
  (app.current_tenant_id(), 'f4000000-0000-7000-8000-000000000001', 1, '90000000-0000-7000-8000-000000000003', 3);
SELECT purchasing.post_supplier_return('f4000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok((pg_temp.bal('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003')).on_hand = 207
              AND EXISTS (SELECT 1 FROM inventory.stock_movements WHERE source_doc_id = 'f4000000-0000-7000-8000-000000000001' AND movement_type = 'supplier_return'),
  'T407 supplier return posts supplier_return movements (210 - 3 = 207)');

\echo '--- Suggested orders'
INSERT INTO inventory.replenishment_rules (tenant_id, org_unit_id, variant_id, reorder_point, max_qty, preferred_supplier_id) VALUES
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000006', '90000000-0000-7000-8000-000000000002', 300, 400, 'f1000000-0000-7000-8000-000000000001');
INSERT INTO inventory.replenishment_rules (tenant_id, org_unit_id, variant_id, reorder_point, max_qty, source_location_id) VALUES
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000005', '90000000-0000-7000-8000-000000000003', 5, 20, '30000000-0000-7000-8000-000000000002');
SELECT pg_temp.put('sugg_wh', purchasing.generate_suggested_orders('30000000-0000-7000-8000-000000000002'));
SELECT pg_temp.ok((SELECT qty_ordered = 204 AND unit_cost = 120 FROM purchasing.purchase_order_lines
                    WHERE po_id = (pg_temp.get('sugg_wh') -> 'purchase_orders' ->> 0)::uuid)
              AND (SELECT source = 'suggested' AND status = 'draft' AND supplier_id = 'f1000000-0000-7000-8000-000000000001'
                     FROM purchasing.purchase_orders WHERE id = (pg_temp.get('sugg_wh') -> 'purchase_orders' ->> 0)::uuid),
  'T408 suggested PO: need 400 - 200 = 200, rounded up to the pack of 12 = 204 (MOQ 24) from the preferred supplier');
SELECT pg_temp.put('sugg_s1', purchasing.generate_suggested_orders('30000000-0000-7000-8000-000000000001'));
SELECT pg_temp.ok((SELECT l.qty_requested = 20 AND t.source_location_id = '30000000-0000-7000-8000-000000000002'
                     FROM inventory.stock_transfer_lines l JOIN inventory.stock_transfers t ON t.id = l.transfer_id
                    WHERE t.id = (pg_temp.get('sugg_s1') -> 'transfers' ->> 0)::uuid),
  'T409 transfer-sourced rule generates a draft transfer from the warehouse instead of a PO');

\echo '--- Inter-company'
INSERT INTO pricing.price_lists (tenant_id, id, owner_org_unit_id, code, name, list_type, currency_code, prices_include_tax) VALUES
  (app.current_tenant_id(), 'f5000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'IC_WHOLESALE', 'Franchise wholesale', 'wholesale', 'PHP', false);
INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel, priority) VALUES
  (app.current_tenant_id(), 'f5000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000007', 'b2b', 10);
INSERT INTO pricing.price_list_items (tenant_id, price_list_id, variant_id, uom_id, price, valid_from) VALUES
  (app.current_tenant_id(), 'f5000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000002', '60000000-0000-7000-8000-000000000001', 200, now() - interval '1 day');
INSERT INTO inventory.stock_transfers (tenant_id, id, source_location_id, dest_location_id) VALUES
  (app.current_tenant_id(), 'f6000000-0000-7000-8000-000000000001', '30000000-0000-7000-8000-000000000002', '30000000-0000-7000-8000-000000000003');
INSERT INTO inventory.stock_transfer_lines (tenant_id, transfer_id, line_no, variant_id, qty_requested) VALUES
  (app.current_tenant_id(), 'f6000000-0000-7000-8000-000000000001', 1, '90000000-0000-7000-8000-000000000002', 5);
SELECT inventory.ship_transfer('f6000000-0000-7000-8000-000000000001');
SELECT pg_temp.ok((SELECT count(*) = 2 AND count(DISTINCT link_id) = 1 AND count(DISTINCT total) = 1
                          AND min(net_amount) = 1000 AND min(tax_amount) = 120
                          AND bool_or(doc_side = 'sale' AND legal_entity_id = '20000000-0000-7000-8000-000000000001')
                          AND bool_or(doc_side = 'purchase' AND legal_entity_id = '20000000-0000-7000-8000-000000000002')
                     FROM purchasing.intercompany_documents WHERE transfer_id = 'f6000000-0000-7000-8000-000000000001'),
  'T410 inter-company shipment creates the seller invoice and buyer receipt with matching amounts (5 x 200 + 12% VAT)');

\echo '--- Loyalty'
SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000001', 500);
SELECT pg_temp.put('ls', pg_temp.sale('{"client_txn_id":"c4000000-0000-7000-8000-000000000001","customer_id":"b2000000-0000-7000-8000-000000000002",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":10}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":350}]}'));
SELECT pg_temp.ok(pg_temp.points() = 3, 'T411 sale of PHP 350 earns floor(350/100) = 3 points (auto-enrolled)');
SELECT pg_temp.put('lp', pg_temp.sale('{"client_txn_id":"c4000000-0000-7000-8000-000000000002","customer_id":"b2000000-0000-7000-8000-000000000002",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000007","amount":2},
              {"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":33}]}'));
SELECT pg_temp.ok(pg_temp.points() = 1, 'T412 paying PHP 2 with points redeems 2 points (3 - 2 = 1; the rest earns nothing)');
SELECT sales.void_sale((pg_temp.get('ls') ->> 'sale_id')::uuid, (pg_temp.get('ls') ->> 'business_date')::date, 'test');
SELECT pg_temp.ok(pg_temp.points() = 0
              AND (SELECT sum(points) FROM crm.loyalty_ledger l JOIN crm.loyalty_accounts a ON a.id = l.account_id
                    WHERE a.customer_id = 'b2000000-0000-7000-8000-000000000002') = pg_temp.points(),
  'T413 voiding the earning sale reverses its points (capped at the balance); ledger = projection');
SELECT pg_temp.expect_error($q$SELECT pg_temp.sale('{"client_txn_id":"c4000000-0000-7000-8000-000000000003","customer_id":"b2000000-0000-7000-8000-000000000002",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000007","amount":35}]}')$q$,
  'P0001', 'T414 cannot pay with more points than the balance');

-- expiry (FIFO): 50 matured points, 20 redeemed => 30 expire
INSERT INTO crm.loyalty_ledger (tenant_id, account_id, entry_type, points, expires_at, notes)
SELECT app.current_tenant_id(), id, 'earn', 50, now() - interval '1 day', 'old points'
  FROM crm.loyalty_accounts WHERE customer_id = 'b2000000-0000-7000-8000-000000000002';
UPDATE crm.loyalty_accounts SET points_balance = points_balance + 50 WHERE customer_id = 'b2000000-0000-7000-8000-000000000002';
SELECT crm.loyalty_post(id, 'earn', 10, NULL, NULL, 'fresh points') FROM crm.loyalty_accounts WHERE customer_id = 'b2000000-0000-7000-8000-000000000002';
SELECT crm.loyalty_post(id, 'redeem', -20, NULL, NULL, 'redeem') FROM crm.loyalty_accounts WHERE customer_id = 'b2000000-0000-7000-8000-000000000002';
SELECT pg_temp.put('before_exp', to_jsonb(pg_temp.points()));
SELECT crm.loyalty_expire();
SELECT pg_temp.ok(pg_temp.points() = (pg_temp.get('before_exp'))::numeric - (
                    (SELECT -sum(points) FROM crm.loyalty_ledger WHERE entry_type = 'expire'))
              AND (SELECT sum(points) FROM crm.loyalty_ledger l JOIN crm.loyalty_accounts a ON a.id = l.account_id
                    WHERE a.customer_id = 'b2000000-0000-7000-8000-000000000002') = pg_temp.points()
              AND (SELECT count(*) = 1 FROM crm.loyalty_ledger WHERE entry_type = 'expire'),
  'T415 expiry removes matured, unspent points (FIFO) and the ledger still equals the projection');

\echo '--- Stored value'
SELECT pg_temp.put('gc', to_jsonb(sales.issue_stored_value('gift_card', 'PHP', 500, NULL, 'GC-TEST-1')));
SELECT pg_temp.put('gs', pg_temp.sale(jsonb_build_object('client_txn_id', 'c4000000-0000-7000-8000-000000000004',
  'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}]'::jsonb,
  'payments', jsonb_build_array(jsonb_build_object('tender_type_id', 'b1000000-0000-7000-8000-000000000005', 'amount', 70,
                                                   'stored_value_account_id', pg_temp.get('gc') ->> 'id')))));
SELECT pg_temp.ok((SELECT balance FROM sales.stored_value_accounts WHERE account_no = 'GC-TEST-1') = 430,
  'T416 gift card pays PHP 70 (500 -> 430)');
SELECT pg_temp.expect_error(format($q$SELECT pg_temp.sale('{"client_txn_id":"c4000000-0000-7000-8000-000000000005",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":20}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000005","amount":700,"stored_value_account_id":"%s"}]}')$q$,
  pg_temp.get('gc') ->> 'id'), 'P0001', 'T417 gift card cannot go below zero');
SELECT sales.void_sale((pg_temp.get('gs') ->> 'sale_id')::uuid, (pg_temp.get('gs') ->> 'business_date')::date, 'test');
SELECT pg_temp.ok((SELECT balance FROM sales.stored_value_accounts WHERE account_no = 'GC-TEST-1') = 500
              AND (SELECT sum(amount) FROM sales.stored_value_ledger l JOIN sales.stored_value_accounts a ON a.id = l.account_id
                    WHERE a.account_no = 'GC-TEST-1') = 500,
  'T418 voiding the sale gives the gift card its PHP 70 back; ledger = balance');

SELECT pg_temp.put('rs', pg_temp.sale('{"client_txn_id":"c4000000-0000-7000-8000-000000000006",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":70}]}'));
SELECT sales.post_return(jsonb_build_object('client_txn_id', 'c4000000-0000-7000-8000-000000000007',
  'terminal_id', '40000000-0000-7000-8000-000000000001',
  'original_sale_id', pg_temp.get('rs') ->> 'sale_id', 'original_business_date', pg_temp.get('rs') ->> 'business_date',
  'reason', 'changed mind',
  'lines', jsonb_build_array(jsonb_build_object('original_line_id',
              (SELECT id FROM sales.sale_lines WHERE sale_id = (pg_temp.get('rs') ->> 'sale_id')::uuid), 'qty', 2)),
  'refunds', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000006","amount":70}]'::jsonb));
SELECT pg_temp.ok((SELECT balance = 70 AND kind = 'store_credit' FROM sales.stored_value_accounts a
                    JOIN sales.stored_value_ledger l ON l.account_id = a.id AND l.source_doc_type = 'sale_return'),
  'T419 refund to store credit issues a credit note worth the refund');

\echo '--- Royalty basis'
SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000002', 0);
SELECT sales.post_sale('{"client_txn_id":"c4000000-0000-7000-8000-000000000008","terminal_id":"40000000-0000-7000-8000-000000000002",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":76}]}');
SELECT pg_temp.ok((SELECT gross_sales = 76 AND sales_count = 1 FROM purchasing.v_franchise_sales_basis
                    WHERE legal_entity_id = '20000000-0000-7000-8000-000000000002')
              AND NOT EXISTS (SELECT 1 FROM purchasing.v_franchise_sales_basis
                    WHERE legal_entity_id = '20000000-0000-7000-8000-000000000001'),
  'T420 royalty basis shows franchise sales only (STORE_014 at the franchise price 38)');

\echo 'ALL TESTS PASSED'
ROLLBACK;
