-- =============================================================================
-- OPERATIONAL SEED — run after 01_demo_seed.sql (needs migrations 00008+).
-- Tenders, numbering, a customer, a milk-tea recipe and opening stock so the
-- demo tenant can sell straight away. Runs as app_user through RLS.
-- =============================================================================
\set ON_ERROR_STOP on
\connect - app_user
BEGIN;
SET LOCAL app.tenant_id    = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id      = 'c0000000-0000-7000-8000-000000000001';
SET LOCAL app.location_ids = '*';

-- Feature modules enabled for the demo tenant (retail_core is always on)
INSERT INTO platform.tenant_features (tenant_id, module_code) VALUES
  (app.current_tenant_id(), 'multi_currency'), (app.current_tenant_id(), 'lot_tracking'),
  (app.current_tenant_id(), 'serial_tracking'), (app.current_tenant_id(), 'fnb'),
  (app.current_tenant_id(), 'franchise'), (app.current_tenant_id(), 'loyalty'),
  (app.current_tenant_id(), 'fiscal_ph_bir');

-- Tenders ---------------------------------------------------------------------
INSERT INTO sales.tender_types (tenant_id, id, code, name, kind, currency_code, opens_drawer, allows_change,
                                is_foreign_currency, requires_reference, sort_order) VALUES
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000001', 'CASH',     'Cash (PHP)',  'cash',    'PHP', true,  true,  false, false, 1),
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000002', 'CASH_USD', 'Cash (USD)',  'cash',    'USD', true,  true,  true,  false, 2),
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000003', 'CARD',     'Credit card', 'card',    NULL,  false, false, false, true,  3),
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000004', 'GCASH',    'GCash',       'ewallet', 'PHP', false, false, false, true,  4),
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000005', 'GIFT',     'Gift card',    'gift_card',      'PHP', false, false, false, false, 5),
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000006', 'CREDIT',   'Store credit', 'store_credit',   'PHP', false, false, false, false, 6),
  (app.current_tenant_id(), 'b1000000-0000-7000-8000-000000000007', 'POINTS',   'Loyalty points','loyalty_points','PHP', false, false, false, false, 7);

-- Loyalty: 1 point per PHP 100, 1 point = PHP 1, points expire after 12 months
INSERT INTO crm.loyalty_programs (tenant_id, id, code, name, currency_code, earn_rules, burn_rules, expiry_months, is_default) VALUES
  (app.current_tenant_id(), 'b5000000-0000-7000-8000-000000000001', 'STARS', 'Demo Stars', 'PHP',
   '{"unit_amount": 100, "points_per_unit": 1}', '{"point_value": 1, "min_points": 0}', 12, true);

-- Numbering: returns per terminal, customers and inventory documents per tenant
INSERT INTO org.document_sequences (tenant_id, scope_type, scope_id, doc_type, prefix, padding, timezone) VALUES
  (app.current_tenant_id(), 'terminal', '40000000-0000-7000-8000-000000000001', 'sales_return', 'RT-001-', 8, 'Asia/Manila'),
  (app.current_tenant_id(), 'terminal', '40000000-0000-7000-8000-000000000002', 'sales_return', 'RT-014-', 8, 'Asia/Manila'),
  (app.current_tenant_id(), 'tenant', NULL, 'customer',         'CUST-', 6, 'Asia/Manila'),
  (app.current_tenant_id(), 'tenant', NULL, 'stock_adjustment', 'ADJ-',  6, 'Asia/Manila'),
  (app.current_tenant_id(), 'tenant', NULL, 'stock_transfer',   'TRF-',  6, 'Asia/Manila'),
  (app.current_tenant_id(), 'tenant', NULL, 'stock_count',      'CNT-',  6, 'Asia/Manila'),
  (app.current_tenant_id(), 'tenant', NULL, 'goods_receipt',    'GRN-',  6, 'Asia/Manila'),
  (app.current_tenant_id(), 'tenant', NULL, 'supplier_return',  'SRT-',  6, 'Asia/Manila');

-- CRM ---------------------------------------------------------------------------
INSERT INTO crm.customer_groups (tenant_id, id, code, name) VALUES
  (app.current_tenant_id(), 'b2000000-0000-7000-8000-000000000001', 'VIP', 'VIP members');
INSERT INTO crm.customers (tenant_id, id, name, phone, email, customer_group_id, consent) VALUES
  (app.current_tenant_id(), 'b2000000-0000-7000-8000-000000000002', 'Maria Santos', '+639171234567', 'maria@example.test',
   'b2000000-0000-7000-8000-000000000001', '{"marketing_sms":{"granted":true,"at":"2026-11-01T00:00:00Z"}}');

-- Milk-tea recipe (tea leaves in grams) ------------------------------------------------
INSERT INTO catalog.products (tenant_id, id, owner_org_unit_id, code, name, base_uom_id, tax_category_id, is_sellable) VALUES
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000010', '10000000-0000-7000-8000-000000000001',
   'TEALEAF', 'Black tea leaves', '60000000-0000-7000-8000-000000000003', '50000000-0000-7000-8000-000000000002', false);
INSERT INTO catalog.product_variants (tenant_id, id, product_id, sku, is_default) VALUES
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000011', '80000000-0000-7000-8000-000000000010', 'TEALEAF', true);
INSERT INTO catalog.recipes (tenant_id, id, variant_id, yield_uom_id) VALUES
  (app.current_tenant_id(), '91000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000008', '60000000-0000-7000-8000-000000000001');
INSERT INTO catalog.recipe_components (tenant_id, recipe_id, component_variant_id, qty, uom_id, waste_pct) VALUES
  (app.current_tenant_id(), '91000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000011', 8, '60000000-0000-7000-8000-000000000003', 0);

-- F&B floor at STORE_001: one area, two tables, BAR (beverages) + default KITCHEN
INSERT INTO fnb.dining_areas (tenant_id, id, location_id, code, name) VALUES
  (app.current_tenant_id(), 'b6000000-0000-7000-8000-000000000001', '30000000-0000-7000-8000-000000000001', 'MAIN', 'Main dining');
INSERT INTO fnb.tables (tenant_id, id, location_id, area_id, code, capacity) VALUES
  (app.current_tenant_id(), 'b6000000-0000-7000-8000-000000000011', '30000000-0000-7000-8000-000000000001', 'b6000000-0000-7000-8000-000000000001', 'T1', 4),
  (app.current_tenant_id(), 'b6000000-0000-7000-8000-000000000012', '30000000-0000-7000-8000-000000000001', 'b6000000-0000-7000-8000-000000000001', 'T2', 2);
INSERT INTO fnb.kitchen_stations (tenant_id, id, location_id, code, name, category_ids, is_default) VALUES
  (app.current_tenant_id(), 'b6000000-0000-7000-8000-000000000021', '30000000-0000-7000-8000-000000000001', 'BAR', 'Bar',
   '{70000000-0000-7000-8000-000000000001}', false),
  (app.current_tenant_id(), 'b6000000-0000-7000-8000-000000000022', '30000000-0000-7000-8000-000000000001', 'KITCHEN', 'Kitchen', '{}', true);

-- Opening stock (lots for lot-tracked items) -----------------------------------------------
INSERT INTO inventory.reason_codes (tenant_id, id, code, name, direction) VALUES
  (app.current_tenant_id(), 'b3000000-0000-7000-8000-000000000001', 'OPENING', 'Opening balance', 'in'),
  (app.current_tenant_id(), 'b3000000-0000-7000-8000-000000000002', 'DAMAGE',  'Damaged',         'out'),
  (app.current_tenant_id(), 'b3000000-0000-7000-8000-000000000003', 'FOUND',   'Found',           'in');
INSERT INTO inventory.stock_lots (tenant_id, id, variant_id, lot_no, expiry_date, unit_cost) VALUES
  (app.current_tenant_id(), 'b4000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', 'COLA-A', current_date + 60, 18),
  (app.current_tenant_id(), 'b4000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000001', 'COLA-B', current_date + 20, 19),
  (app.current_tenant_id(), 'b4000000-0000-7000-8000-000000000003', '90000000-0000-7000-8000-000000000005', 'BUN-1',  current_date + 4,  6),
  (app.current_tenant_id(), 'b4000000-0000-7000-8000-000000000004', '90000000-0000-7000-8000-000000000006', 'PATTY-1', current_date + 30, 420);

SELECT inventory.post_movement(p_location_id => loc, p_variant_id => v, p_qty => q, p_movement_type => 'opening_balance',
                               p_unit_cost => c, p_lot_id => lot, p_reason_code_id => 'b3000000-0000-7000-8000-000000000001')
  FROM (VALUES
    -- STORE_001
    ('30000000-0000-7000-8000-000000000001'::uuid, '90000000-0000-7000-8000-000000000001'::uuid, 48::numeric, NULL::numeric, 'b4000000-0000-7000-8000-000000000001'::uuid),
    ('30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', 24, NULL, 'b4000000-0000-7000-8000-000000000002'),
    ('30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000005', 50, NULL, 'b4000000-0000-7000-8000-000000000003'),
    ('30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000006', 10, NULL, 'b4000000-0000-7000-8000-000000000004'),
    ('30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000002', 30, 150,  NULL),
    ('30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000009', 5000, 0.4, NULL),
    ('30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000011', 2000, 0.9, NULL),
    -- STORE_014 (franchise)
    ('30000000-0000-7000-8000-000000000003', '90000000-0000-7000-8000-000000000001', 24, NULL, 'b4000000-0000-7000-8000-000000000001'),
    ('30000000-0000-7000-8000-000000000003', '90000000-0000-7000-8000-000000000002', 10, 150,  NULL),
    -- WH_01
    ('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000002', 200, 140, NULL),
    ('30000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000003', 200, 140, NULL)
  ) AS x(loc, v, q, c, lot);
COMMIT;
