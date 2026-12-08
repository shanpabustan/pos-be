-- =============================================================================
-- VERIFICATION SUITE — Phase 3 (sales / POS)
--   psql -U app_user -d posmms -f tests/verify_phase3.sql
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

-- results shared between steps
CREATE TEMP TABLE ctx (k text PRIMARY KEY, v jsonb);
CREATE FUNCTION pg_temp.put(p_k text, p_v jsonb) RETURNS jsonb LANGUAGE sql AS $$
  INSERT INTO ctx VALUES (p_k, p_v) ON CONFLICT (k) DO UPDATE SET v = EXCLUDED.v RETURNING v
$$;
CREATE FUNCTION pg_temp.get(p_k text) RETURNS jsonb LANGUAGE sql AS $$ SELECT v FROM ctx WHERE k = p_k $$;

-- POS sale at STORE_001 / POS-01 (the cashier is the owner's membership)
CREATE FUNCTION pg_temp.sale(p jsonb) RETURNS jsonb LANGUAGE sql AS $$
  SELECT sales.post_sale(jsonb_build_object('terminal_id', '40000000-0000-7000-8000-000000000001',
                                            'cashier_membership_id', 'd1000000-0000-7000-8000-000000000001') || p)
$$;
CREATE FUNCTION pg_temp.oh(p_var uuid) RETURNS numeric LANGUAGE sql AS $$
  SELECT COALESCE(sum(on_hand), 0) FROM inventory.stock_balances
   WHERE location_id = '30000000-0000-7000-8000-000000000001' AND variant_id = p_var
$$;
CREATE FUNCTION pg_temp.agt() RETURNS numeric LANGUAGE sql AS $$
  SELECT accumulated_grand_total FROM sales.terminal_fiscal_counters WHERE terminal_id = '40000000-0000-7000-8000-000000000001'
$$;

SET LOCAL app.tenant_id    = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id      = 'c0000000-0000-7000-8000-000000000001';
SET LOCAL app.location_ids = '*';

-- shorthand ids
\set COLA     '"90000000-0000-7000-8000-000000000001"'
\set TEE      '"90000000-0000-7000-8000-000000000002"'
\set COMBO    '"90000000-0000-7000-8000-000000000007"'
\set MILKTEA  '"90000000-0000-7000-8000-000000000008"'
\set CASH     '"b1000000-0000-7000-8000-000000000001"'
\set USD      '"b1000000-0000-7000-8000-000000000002"'
\set CARD     '"b1000000-0000-7000-8000-000000000003"'

SELECT pg_temp.put('session', to_jsonb(sales.open_cash_session('40000000-0000-7000-8000-000000000001', 1000)));
SELECT pg_temp.expect_error($q$SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000001', 0)$q$,
  'P0001', 'T300 only one open cash session per terminal');

\echo '--- Idempotency, totals, VAT buckets'
SELECT pg_temp.put('s1', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000001",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}], "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":100}]}'));
SELECT pg_temp.put('s1b', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000001",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}], "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":100}]}'));
SELECT pg_temp.ok((pg_temp.get('s1b') ->> 'duplicate')::boolean
              AND pg_temp.get('s1b') ->> 'sale_id' = pg_temp.get('s1') ->> 'sale_id'
              AND (SELECT count(*) FROM sales.sales WHERE client_txn_id = 'c3000000-0000-7000-8000-000000000001') = 1,
  'T301 the same client_txn_id posted twice gives one sale and returns the same id');
SELECT pg_temp.ok((SELECT total = 70 AND vatable_sales = 62.5 AND vat_amount = 7.5 AND vat_exempt_sales = 0
                          AND paid_total = 100 AND change_total = 30
                     FROM sales.sales WHERE id = (pg_temp.get('s1') ->> 'sale_id')::uuid),
  'T302 VAT-inclusive totals: 2 x 35 = 70 -> vatable 62.50 + VAT 7.50, change 30');
SELECT pg_temp.ok((SELECT doc_no FROM sales.sales WHERE id = (pg_temp.get('s1') ->> 'sale_id')::uuid) LIKE 'SI-001-%',
  'T303 online sale numbered from the terminal sequence');

\echo '--- Statutory discount (SC)'
SELECT pg_temp.put('sc', pg_temp.sale(jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000002',
  'lines', jsonb_build_array(jsonb_build_object('variant_id', '90000000-0000-7000-8000-000000000001', 'qty', 1,
     'discounts', jsonb_build_array(jsonb_build_object(
        'discount_type_id', (SELECT id FROM pricing.discount_types WHERE code = 'SC'),
        'captured', '{"id_no":"OSCA-12345","name":"Lola Remedios"}'::jsonb)))),
  'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":25}]'::jsonb)));
SELECT pg_temp.ok((SELECT total = 25 AND vat_exempt_sales = 25 AND vat_amount = 0 AND vatable_sales = 0 AND discount_total = 6.25
                     FROM sales.sales WHERE id = (pg_temp.get('sc') ->> 'sale_id')::uuid)
              AND (SELECT captured ->> 'id_no' = 'OSCA-12345' AND tax_effect = 'vat_exempt' FROM sales.sale_line_discounts
                    WHERE sale_id = (pg_temp.get('sc') ->> 'sale_id')::uuid),
  'T304 SC: 20% off VAT-exclusive 31.25 = 6.25, VAT-exempt, pays 25.00, ID captured');
SELECT pg_temp.expect_error(format($q$SELECT pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000003",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1,
            "discounts":[{"discount_type_id":"%s","captured":{"id_no":"X"}}]}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":25}]}')$q$,
  (SELECT id FROM pricing.discount_types WHERE code = 'SC')),
  'P0001', 'T305 SC discount requires the captured name');

\echo '--- Bundles, recipes, modifiers'
INSERT INTO pricing.price_list_items (tenant_id, price_list_id, variant_id, uom_id, price, valid_from) VALUES
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000007',
   '60000000-0000-7000-8000-000000000001', 150, now() - interval '1 day');
SELECT pg_temp.put('combo', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000004",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000007","qty":1}], "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":150}]}'));
SELECT pg_temp.ok(
  (SELECT array_agg(v.sku::text || ':' || m.movement_type || ':' || round(m.qty, 4)::text ORDER BY v.sku)
     FROM inventory.stock_movements m JOIN catalog.product_variants v ON v.id = m.variant_id
    WHERE m.source_doc_id = (pg_temp.get('combo') ->> 'sale_id')::uuid)
  = '{BUN:recipe_consumption:-1.0000,COLA330:sale:-1.0000,PATTY:recipe_consumption:-0.1224}',
  'T306 bundle -> burger recipe (bun 1, patty 120g + 2% waste = 0.1224 kg) + cola');
SELECT pg_temp.ok((SELECT lot_no = 'COLA-B' FROM inventory.stock_movements m JOIN inventory.stock_lots l ON l.id = m.lot_id
                    WHERE m.source_doc_id = (pg_temp.get('combo') ->> 'sale_id')::uuid AND m.variant_id = '90000000-0000-7000-8000-000000000001'),
  'T307 sale picks the cola lot that expires first (FEFO)');
SELECT pg_temp.ok((SELECT cost_total > 0 FROM sales.sales WHERE id = (pg_temp.get('combo') ->> 'sale_id')::uuid),
  'T308 sale carries the cost of consumed components');

SELECT pg_temp.put('tea', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000005",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000008","qty":2,"modifiers":[{"modifier_option_id":"93000000-0000-7000-8000-000000000003"}]}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":220}]}'));
SELECT pg_temp.ok((SELECT total = 220 FROM sales.sales WHERE id = (pg_temp.get('tea') ->> 'sale_id')::uuid)
              AND (SELECT count(*) = 1 FROM sales.sale_lines WHERE sale_id = (pg_temp.get('tea') ->> 'sale_id')::uuid
                    AND line_type = 'modifier' AND parent_line_id IS NOT NULL AND qty = 2 AND line_total = 30)
              AND (SELECT array_agg(v.sku::text || ':' || round(m.qty)::text ORDER BY v.sku)
                     FROM inventory.stock_movements m JOIN catalog.product_variants v ON v.id = m.variant_id
                    WHERE m.source_doc_id = (pg_temp.get('tea') ->> 'sale_id')::uuid) = '{PEARLS:-60,TEALEAF:-16}',
  'T309 recipe + modifier: 2 milk teas (2x95) + pearls (2x15); tea 16g, pearls 60g consumed');

\echo '--- Payments'
SELECT pg_temp.put('usd', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000006",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}], "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000002","amount":2}]}'));
SELECT pg_temp.ok((SELECT amount = 2 AND currency_code = 'USD' AND fx_rate = 58.5 AND amount_local = 117 AND change_given = 47 AND amount_base = 70
                     FROM sales.sale_payments WHERE sale_id = (pg_temp.get('usd') ->> 'sale_id')::uuid)
              AND (SELECT array_agg(currency_code || ':' || movement_type || ':' || round(amount)::text ORDER BY currency_code DESC)
                     FROM sales.cash_movements WHERE source_doc_id = (pg_temp.get('usd') ->> 'sale_id')::uuid)
                  = '{USD:sale_cash:2,PHP:change_given:-47}',
  'T310 multi-currency: USD 2 @58.50 = PHP 117, change PHP 47, base amount 70 reconciles');
SELECT pg_temp.expect_error($q$SELECT pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000007",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":50}]}')$q$,
  'P0001', 'T311 short payment rejected');
SELECT pg_temp.expect_error($q$SELECT pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000008",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000003","amount":70}]}')$q$,
  'P0001', 'T312 card tender requires a reference');
SELECT pg_temp.expect_error($q$SELECT pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000009",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":2}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000003","amount":80,"reference":"AUTH1"}]}')$q$,
  'P0001', 'T313 overpaying with a non-cash tender rejected (no change from cards)');
SELECT pg_temp.expect_error($q$SELECT pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000010",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1,"unit_price":1}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":1}]}')$q$,
  '42501', 'T314 online price override blocked when the product does not allow it');

\echo '--- Offline numbering'
SELECT pg_temp.put('blk', to_jsonb(org.reserve_sequence_block('41000000-0000-7000-8000-000000000001',
                                                               '40000000-0000-7000-8000-000000000001', 10)));
SELECT pg_temp.put('off', pg_temp.sale(jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000011',
  'is_offline', true, 'captured_at', now() - interval '1 hour',
  'doc_no', 'SI-001-' || lpad((pg_temp.get('blk') ->> 'range_start'), 10, '0'),
  'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1,"unit_price":30}]'::jsonb,
  'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":30}]'::jsonb)));
SELECT pg_temp.ok((SELECT is_offline AND price_mismatch AND total = 30 FROM sales.sales WHERE id = (pg_temp.get('off') ->> 'sale_id')::uuid)
              AND jsonb_array_length(pg_temp.get('off') -> 'warnings') = 1,
  'T315 offline sale with a number from the terminal block accepted; device price kept, price_mismatch flagged');
SELECT pg_temp.expect_error(format($q$SELECT pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000012",
  "is_offline":true, "doc_no":"SI-001-%s",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1}],
  "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":35}]}')$q$,
  lpad(((pg_temp.get('blk') ->> 'range_end')::bigint + 50)::text, 10, '0')),
  'P0001', 'T316 offline number outside the terminal''s active block rejected');

\echo '--- Void'
SELECT pg_temp.put('agt_before_void', to_jsonb(pg_temp.agt()));
SELECT pg_temp.put('cola_before', to_jsonb(pg_temp.oh('90000000-0000-7000-8000-000000000001')));
SELECT pg_temp.put('v', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000013",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":3}], "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":105}]}'));
SELECT sales.void_sale((pg_temp.get('v') ->> 'sale_id')::uuid, (pg_temp.get('v') ->> 'business_date')::date, 'customer changed mind');
SELECT pg_temp.ok(pg_temp.oh('90000000-0000-7000-8000-000000000001') = (pg_temp.get('cola_before'))::numeric
              AND (SELECT status = 'voided' FROM sales.sales WHERE id = (pg_temp.get('v') ->> 'sale_id')::uuid)
              AND (SELECT void_count = 1 AND void_amount = 105 FROM sales.terminal_fiscal_counters
                    WHERE terminal_id = '40000000-0000-7000-8000-000000000001'),
  'T317 void restores stock and is counted in the fiscal counters');
SELECT pg_temp.ok(pg_temp.agt() = (pg_temp.get('agt_before_void'))::numeric + 105,
  'T318 the accumulated grand total is not reduced by a void');
SELECT pg_temp.expect_error($q$UPDATE sales.terminal_fiscal_counters SET accumulated_grand_total = 0$q$,
  'P0001', 'T319 the accumulated grand total can never decrease');
SELECT pg_temp.expect_error(format($q$SELECT sales.void_sale('%s', '%s', 'again')$q$,
  pg_temp.get('v') ->> 'sale_id', pg_temp.get('v') ->> 'business_date'),
  'P0001', 'T320 a voided sale cannot be voided again');

\echo '--- Returns'
SELECT pg_temp.put('r', pg_temp.sale('{"client_txn_id":"c3000000-0000-7000-8000-000000000014",
  "lines":[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":4}], "payments":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":140}]}'));
SELECT pg_temp.put('rline', to_jsonb((SELECT id FROM sales.sale_lines WHERE sale_id = (pg_temp.get('r') ->> 'sale_id')::uuid)));
SELECT pg_temp.put('cola_before_ret', to_jsonb(pg_temp.oh('90000000-0000-7000-8000-000000000001')));
SELECT pg_temp.put('ret1', sales.post_return(jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000015',
  'terminal_id', '40000000-0000-7000-8000-000000000001',
  'original_sale_id', pg_temp.get('r') ->> 'sale_id', 'original_business_date', pg_temp.get('r') ->> 'business_date',
  'reason', 'dented can', 'lines', jsonb_build_array(jsonb_build_object('original_line_id', pg_temp.get('rline'), 'qty', 1)),
  'refunds', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":35}]'::jsonb)));
SELECT pg_temp.ok((pg_temp.get('ret1') ->> 'refund_total')::numeric = 35
              AND pg_temp.oh('90000000-0000-7000-8000-000000000001') = (pg_temp.get('cola_before_ret'))::numeric + 1
              AND pg_temp.get('ret1') ->> 'doc_no' LIKE 'RT-001-%',
  'T321 partial return refunds pro rata, restocks the same lot, own document number');
SELECT pg_temp.expect_error(format($q$SELECT sales.post_return('{"client_txn_id":"c3000000-0000-7000-8000-000000000016",
  "terminal_id":"40000000-0000-7000-8000-000000000001",
  "original_sale_id":"%s","original_business_date":"%s","reason":"x",
  "lines":[{"original_line_id":%s,"qty":4}],
  "refunds":[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":140}]}')$q$,
  pg_temp.get('r') ->> 'sale_id', pg_temp.get('r') ->> 'business_date', pg_temp.get('rline')),
  'P0001', 'T322 a return cannot exceed the quantity sold minus already returned');
SELECT pg_temp.put('ret2', sales.post_return(jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000017',
  'terminal_id', '40000000-0000-7000-8000-000000000001',
  'original_sale_id', pg_temp.get('r') ->> 'sale_id', 'original_business_date', pg_temp.get('r') ->> 'business_date',
  'reason', 'rest of the pack', 'lines', jsonb_build_array(jsonb_build_object('original_line_id', pg_temp.get('rline'), 'qty', 3)),
  'refunds', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000001","amount":105}]'::jsonb)));
SELECT pg_temp.ok((SELECT sum(refund_amount) FROM sales.sale_return_lines WHERE original_line_id = (pg_temp.get('rline') #>> '{}')::uuid) = 140,
  'T323 all returns of a line add up exactly to its line total');
SELECT pg_temp.expect_error(format($q$SELECT sales.void_sale('%s', '%s', 'x')$q$,
  pg_temp.get('r') ->> 'sale_id', pg_temp.get('r') ->> 'business_date'),
  'P0001', 'T324 a sale with returns cannot be voided');

\echo '--- Immutability, scope, outbox'
SELECT pg_temp.expect_error($q$UPDATE sales.sales SET notes = 'edited'$q$, 'P0001', 'T325 posted sales are immutable');
SELECT pg_temp.expect_error($q$DELETE FROM sales.sale_lines$q$, '42501', 'T326 app_user cannot delete sale lines');
SELECT pg_temp.ok((SELECT count(*) FROM integration.outbox_events WHERE event_type = 'sale.completed') >= 7
              AND (SELECT count(*) FROM integration.outbox_events WHERE event_type = 'sale.voided') = 1
              AND (SELECT count(*) FROM integration.outbox_events WHERE event_type = 'sale.returned') = 2,
  'T327 outbox events written in the same transaction');

\echo '--- Cash session'
SELECT sales.cash_operation((pg_temp.get('session') ->> 'id')::uuid, 'pay_in', 50, 'change fund top-up');
SELECT sales.cash_operation((pg_temp.get('session') ->> 'id')::uuid, 'pay_out', 20, 'ice delivery');
SELECT sales.cash_operation((pg_temp.get('session') ->> 'id')::uuid, 'drop', 300, 'safe drop');
SELECT pg_temp.ok(sales.expected_cash((pg_temp.get('session') ->> 'id')::uuid) =
    1000                                                                                              -- float
  + (SELECT sum(sp.amount) FROM sales.sale_payments sp JOIN sales.sales s ON s.id = sp.sale_id AND s.business_date = sp.business_date
      WHERE s.cash_session_id = (pg_temp.get('session') ->> 'id')::uuid AND sp.tender_kind = 'cash' AND sp.currency_code = 'PHP')  -- cash taken
  - (SELECT sum(change_total) FROM sales.sales WHERE cash_session_id = (pg_temp.get('session') ->> 'id')::uuid)                     -- change
  - (SELECT 105)                                                                                      -- voided sale returned to customer
  - (SELECT sum(amount_local) FROM sales.sale_return_payments)                                        -- cash refunds
  + 50 - 20 - 300,                                                                                    -- pay-in, pay-out, drop
  'T328 expected cash = float + cash sales - change - voids - refunds + pay-ins - pay-outs - drops');
SELECT pg_temp.put('x', to_jsonb(sales.generate_reading('x', '40000000-0000-7000-8000-000000000001',
                                                        (pg_temp.get('session') ->> 'business_date')::date,
                                                        (pg_temp.get('session') ->> 'id')::uuid)));
SELECT pg_temp.ok((pg_temp.get('x') ->> 'reading_type') = 'x' AND (pg_temp.get('x') ->> 'reading_no') IS NULL,
  'T329 X reading for the cash session (no Z counter)');
SELECT pg_temp.put('closed', to_jsonb(sales.close_cash_session((pg_temp.get('session') ->> 'id')::uuid,
                                      sales.expected_cash((pg_temp.get('session') ->> 'id')::uuid) - 5)));
SELECT pg_temp.ok((pg_temp.get('closed') ->> 'variance')::numeric = -5 AND pg_temp.get('closed') ->> 'status' = 'closed',
  'T330 closing a session records counted vs expected (variance -5)');

\echo '--- Z reading'
SELECT pg_temp.put('z', to_jsonb(sales.generate_reading('z', '40000000-0000-7000-8000-000000000001',
                                                        (pg_temp.get('s1') ->> 'business_date')::date)));
SELECT pg_temp.ok((pg_temp.get('z') ->> 'sales_count')::int =
                    (SELECT count(*) FROM sales.sales WHERE terminal_id = '40000000-0000-7000-8000-000000000001'
                        AND business_date = (pg_temp.get('s1') ->> 'business_date')::date AND status = 'completed')
              AND (pg_temp.get('z') ->> 'net_sales')::numeric =
                    (SELECT sum(total) FROM sales.sales WHERE terminal_id = '40000000-0000-7000-8000-000000000001'
                        AND business_date = (pg_temp.get('s1') ->> 'business_date')::date AND status = 'completed')
              AND (pg_temp.get('z') ->> 'vat_amount')::numeric =
                    (SELECT sum(vat_amount) FROM sales.sales WHERE terminal_id = '40000000-0000-7000-8000-000000000001'
                        AND business_date = (pg_temp.get('s1') ->> 'business_date')::date AND status = 'completed')
              AND (pg_temp.get('z') ->> 'void_count')::int = 1 AND (pg_temp.get('z') ->> 'return_amount')::numeric = 140
              AND (pg_temp.get('z') ->> 'reading_no')::int = 1
              AND (pg_temp.get('z') ->> 'agt_after')::numeric - (pg_temp.get('z') ->> 'agt_before')::numeric
                  = (SELECT sum(total) FROM sales.sales WHERE terminal_id = '40000000-0000-7000-8000-000000000001'),
  'T331 Z reading totals equal the aggregate of the day''s sales; AGT before/after consistent');
SELECT pg_temp.expect_error(format($q$SELECT sales.generate_reading('z', '40000000-0000-7000-8000-000000000001', '%s')$q$,
  pg_temp.get('s1') ->> 'business_date'), 'P0001', 'T332 only one Z reading per terminal and business date');

\echo '--- Offline sync batch'
SELECT pg_temp.put('batch', to_jsonb(sales.sync_batch('40000000-0000-7000-8000-000000000001', 'c3000000-0000-7000-8000-0000000000b1',
  jsonb_build_array(
    jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000020', 'doc_no',
       'SI-001-' || lpad(((pg_temp.get('blk') ->> 'range_start')::bigint + 1)::text, 10, '0'),
       'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1}]'::jsonb,
       'payments', '[{"tender_type_id":"b1000000-0000-7000-8000-000000000003","amount":35,"reference":"A1"}]'::jsonb),
    jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000001'),                -- already posted
    jsonb_build_object('client_txn_id', 'c3000000-0000-7000-8000-000000000021', 'doc_no', 'BAD',
       'lines', '[{"variant_id":"90000000-0000-7000-8000-000000000001","qty":1}]'::jsonb)))));
SELECT pg_temp.ok((pg_temp.get('batch') ->> 'accepted')::int = 1 AND (pg_temp.get('batch') ->> 'duplicates')::int = 1
              AND (pg_temp.get('batch') ->> 'rejected')::int = 1,
  'T333 sync batch: 1 accepted, 1 duplicate, 1 rejected (bad sale does not sink the batch)');
SELECT pg_temp.ok((sales.sync_batch('40000000-0000-7000-8000-000000000001', 'c3000000-0000-7000-8000-0000000000b1', '[]')).id
                   = (pg_temp.get('batch') ->> 'id')::uuid,
  'T334 re-sending the same batch is a no-op');

SET LOCAL app.location_ids = '{30000000-0000-7000-8000-000000000003}';
SELECT pg_temp.ok((SELECT count(*) FROM sales.sales WHERE location_id = '30000000-0000-7000-8000-000000000001') = 0
              AND (SELECT count(*) FROM sales.sale_payments WHERE location_id = '30000000-0000-7000-8000-000000000001') = 0,
  'T335 a STORE_014-scoped session cannot see STORE_001 sales or payments');

\echo 'ALL TESTS PASSED'
ROLLBACK;
