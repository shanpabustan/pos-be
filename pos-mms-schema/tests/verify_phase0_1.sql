-- =============================================================================
-- VERIFICATION SUITE — Phase 0 + 1
-- Run as app_user (the API role) after migrations + seed:
--   psql -U app_user -d posmms -f tests/verify_phase0_1.sql
-- Everything runs in one transaction and is rolled back. Any failed ASSERT or
-- unexpected error stops the script (ON_ERROR_STOP).
-- =============================================================================
\set ON_ERROR_STOP on
\set QUIET on
BEGIN;

-- Helper: expect a statement to fail with a given SQLSTATE class/name.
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

\echo '--- Tenancy / RLS'
SELECT pg_temp.ok((SELECT count(*) FROM catalog.products) = 0,
  'T01 no tenant context => zero rows (fail closed)');

SET LOCAL app.tenant_id = 'bbbbbbbb-0000-7000-8000-000000000001';
SELECT pg_temp.ok((SELECT count(*) FROM catalog.products) = 0
              AND (SELECT count(*) FROM org.org_units) = 1
              AND (SELECT count(*) FROM platform.tenants) = 1,
  'T02 tenant B sees only its own rows');

SELECT pg_temp.expect_error(
  $q$INSERT INTO catalog.uoms (tenant_id, code, name, uom_class)
     VALUES ('aaaaaaaa-0000-7000-8000-000000000001', 'HACK', 'x', 'count')$q$,
  '42501', 'T03 cannot write rows for another tenant (RLS WITH CHECK)');

-- FK checks bypass RLS, so a single-column FK would let B point at A's rows.
-- Composite (tenant_id, id) FKs make that structurally impossible.
SELECT pg_temp.expect_error(
  $q$INSERT INTO catalog.products (tenant_id, owner_org_unit_id, code, name, category_id, base_uom_id, tax_category_id)
     VALUES (app.current_tenant_id(), '1b000000-0000-7000-8000-000000000001', 'X', 'x',
             '70000000-0000-7000-8000-000000000001',          -- tenant A category
             '6b000000-0000-7000-8000-000000000001', '5b000000-0000-7000-8000-000000000001')$q$,
  '23503', 'T04 cross-tenant reference blocked by composite FK');

SELECT pg_temp.expect_error($q$SELECT password_hash FROM iam.users$q$,
  '42501', 'T05 API role cannot read password hashes (column grants)');

SET LOCAL app.tenant_id = 'aaaaaaaa-0000-7000-8000-000000000001';

\echo '--- Org hierarchy'
SELECT pg_temp.ok(
  (SELECT legal_entity_id FROM org.locations WHERE code = 'STORE_014') = '20000000-0000-7000-8000-000000000002',
  'T06 location legal_entity derived from nearest legal_entity ancestor');

SELECT pg_temp.expect_error(
  $q$INSERT INTO org.org_units (tenant_id, parent_id, unit_type, code, name)
     VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000008', 'group', 'BAD', 'under a store')$q$,
  'P0001', 'T07 locations are leaves');

SELECT pg_temp.expect_error(
  $q$UPDATE org.org_units SET parent_id = '10000000-0000-7000-8000-000000000003'
      WHERE id = '10000000-0000-7000-8000-000000000002'$q$,
  'P0001', 'T08 cycle prevented when moving a node under its descendant');

SAVEPOINT move_test;
INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name) VALUES
  (app.current_tenant_id(), '10000000-0000-7000-8000-0000000000aa', '10000000-0000-7000-8000-000000000002', 'region', 'VIS', 'Visayas');
UPDATE org.org_units SET parent_id = '10000000-0000-7000-8000-0000000000aa'
 WHERE id = '10000000-0000-7000-8000-000000000007';
SELECT pg_temp.ok(
  (SELECT s.path <@ v.path AND s.depth = 5
     FROM org.org_units s, org.org_units v
    WHERE s.code = 'STORE_014' AND v.code = 'VIS'),
  'T09 moving a franchisee re-paths its whole subtree');
ROLLBACK TO move_test;

\echo '--- IAM scoping'
SELECT pg_temp.ok(
  iam.accessible_location_ids('d1000000-0000-7000-8000-000000000002') = ARRAY['30000000-0000-7000-8000-000000000003']::uuid[],
  'T10 franchise cashier scoped to STORE_014 only');
SELECT pg_temp.ok(iam.accessible_location_ids('d1000000-0000-7000-8000-000000000001') IS NULL,
  'T11 owner at root => all locations (app sets app.location_ids = *)');
SELECT pg_temp.ok(
      iam.has_permission('d1000000-0000-7000-8000-000000000002', 'sales.sell', '10000000-0000-7000-8000-000000000008')
  AND NOT iam.has_permission('d1000000-0000-7000-8000-000000000002', 'sales.sell', '10000000-0000-7000-8000-000000000005')
  AND NOT iam.has_permission('d1000000-0000-7000-8000-000000000002', 'sales.void', '10000000-0000-7000-8000-000000000008'),
  'T12 permission checks respect org subtree');

\echo '--- Pricing inheritance'
SELECT pg_temp.ok((SELECT unit_price FROM pricing.resolve_price(
    '30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001')) = 35,
  'T13 HQ store gets HQ price (35)');
SELECT pg_temp.ok((SELECT unit_price FROM pricing.resolve_price(
    '30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 6)) = 33,
  'T14 quantity tier (6+ => 33)');
SELECT pg_temp.ok((SELECT unit_price FROM pricing.resolve_price(
    '30000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000004')) = 780,
  'T15 per-UoM price (CASE => 780)');
SELECT pg_temp.ok((SELECT unit_price FROM pricing.resolve_price(
    '30000000-0000-7000-8000-000000000003', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001')) = 38,
  'T16 franchise store: nearest list wins on POS (38)');
SELECT pg_temp.ok((SELECT unit_price FROM pricing.resolve_price(
    '30000000-0000-7000-8000-000000000003', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 1, 'ecommerce')) = 35,
  'T17 franchise list is POS-only; ecommerce falls back to HQ (35)');

SAVEPOINT lock_test;
INSERT INTO org.org_policies (tenant_id, org_unit_id, resource, allow_override, allow_local_create)
VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000003', 'pricing.price', false, true);
SELECT pg_temp.ok((SELECT unit_price FROM pricing.resolve_price(
    '30000000-0000-7000-8000-000000000003', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001')) = 35,
  'T18 HQ locks prices at NCR => franchise override ignored (35)');
SELECT pg_temp.expect_error(
  $q$INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel)
     VALUES (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000008', 'any')$q$,
  '42501', 'T19 new price assignment below a lock is rejected');
-- strictest-wins: franchisee cannot re-open what HQ locked
INSERT INTO org.org_policies (tenant_id, org_unit_id, resource, allow_override)
VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000007', 'pricing.price', true);
SELECT pg_temp.ok((SELECT NOT allow_override FROM org.effective_policy('10000000-0000-7000-8000-000000000008', 'pricing.price')),
  'T20 descendants can tighten, never loosen, an ancestor policy');
ROLLBACK TO lock_test;

SELECT pg_temp.expect_error(
  $q$INSERT INTO pricing.price_list_items (tenant_id, price_list_id, variant_id, uom_id, min_qty, price, valid_from)
     VALUES (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001',
             '60000000-0000-7000-8000-000000000001', 1, 36, '2026-06-01')$q$,
  '23P01', 'T21 overlapping price validity rejected (exclusion constraint)');

\echo '--- Catalog policies & resolution'
SAVEPOINT catalog_test;
INSERT INTO org.org_policies (tenant_id, org_unit_id, resource, allow_local_create)
VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000002', 'catalog.product', false);
SELECT pg_temp.expect_error(
  $q$INSERT INTO catalog.products (tenant_id, owner_org_unit_id, code, name, base_uom_id, tax_category_id)
     VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000007', 'LOCAL1', 'Local item',
             '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002')$q$,
  '42501', 'T22 franchisee blocked from local products when HQ forbids');
ROLLBACK TO catalog_test;

SAVEPOINT catalog_test2;
INSERT INTO catalog.products (tenant_id, id, owner_org_unit_id, code, name, base_uom_id, tax_category_id)
VALUES (app.current_tenant_id(), '80000000-0000-7000-8000-0000000000aa', '10000000-0000-7000-8000-000000000007',
        'LOCAL1', 'XYZ local pastry', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002');
INSERT INTO catalog.product_variants (tenant_id, id, product_id, sku, is_default)
VALUES (app.current_tenant_id(), '90000000-0000-7000-8000-0000000000aa', '80000000-0000-7000-8000-0000000000aa', 'LOCAL1', true);
SELECT pg_temp.ok(
      (SELECT is_visible FROM catalog.effective_variant('10000000-0000-7000-8000-000000000008', '90000000-0000-7000-8000-0000000000aa'))
  AND NOT (SELECT is_visible FROM catalog.effective_variant('10000000-0000-7000-8000-000000000005', '90000000-0000-7000-8000-0000000000aa')),
  'T23 franchisee local item visible in its store only');

INSERT INTO org.org_policies (tenant_id, org_unit_id, resource, locked_fields)
VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000001', 'catalog.assortment', '{display_name}');
INSERT INTO catalog.assortments (tenant_id, org_unit_id, variant_id, is_ranged)
VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000007', '90000000-0000-7000-8000-000000000002', false);
SELECT pg_temp.ok(
      NOT (SELECT is_ranged FROM catalog.effective_variant('10000000-0000-7000-8000-000000000008', '90000000-0000-7000-8000-000000000002'))
  AND     (SELECT is_ranged FROM catalog.effective_variant('10000000-0000-7000-8000-000000000005', '90000000-0000-7000-8000-000000000002')),
  'T24 franchisee de-ranges a SKU; HQ stores unaffected');
SELECT pg_temp.expect_error(
  $q$INSERT INTO catalog.assortments (tenant_id, org_unit_id, variant_id, display_name)
     VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000008', '90000000-0000-7000-8000-000000000001', 'Kola')$q$,
  '42501', 'T25 locked field (display_name) cannot be overridden');
ROLLBACK TO catalog_test2;

SELECT pg_temp.expect_error(
  $q$INSERT INTO catalog.products (tenant_id, owner_org_unit_id, code, name, product_type, inventory_mode, base_uom_id, tax_category_id)
     VALUES (app.current_tenant_id(), '10000000-0000-7000-8000-000000000001', 'BADSVC', 'x', 'service', 'stocked',
             '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002')$q$,
  '23514', 'T26 services cannot be stocked (check constraint)');

SELECT pg_temp.ok(
      catalog.convert_qty('80000000-0000-7000-8000-000000000001', 2, '60000000-0000-7000-8000-000000000004', '60000000-0000-7000-8000-000000000001') = 48
  AND catalog.convert_qty('80000000-0000-7000-8000-000000000005', 0.12, '60000000-0000-7000-8000-000000000002', '60000000-0000-7000-8000-000000000003') = 120
  AND catalog.convert_qty('80000000-0000-7000-8000-000000000001', 1, '60000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000002') IS NULL,
  'T27 UoM conversion: 2 CASE = 48 PCS, 0.12 KG = 120 G, PCS->KG not convertible');

SELECT pg_temp.ok((SELECT c.path <@ p.path FROM catalog.categories c, catalog.categories p
                    WHERE c.code = 'BEV_SOFT' AND p.code = 'BEV'),
  'T28 category tree paths maintained');

\echo '--- Document numbering'
SELECT pg_temp.ok(
      org.next_document_number('41000000-0000-7000-8000-000000000001') = 'SI-001-0000000001'
  AND org.next_document_number('41000000-0000-7000-8000-000000000001') = 'SI-001-0000000002',
  'T29 gapless sequential receipt numbers');
SELECT pg_temp.ok(
  (SELECT range_start = 3 AND range_end = 502
     FROM org.reserve_sequence_block('41000000-0000-7000-8000-000000000001', '40000000-0000-7000-8000-000000000001', 500))
  AND org.next_document_number('41000000-0000-7000-8000-000000000001') = 'SI-001-0000000503',
  'T30 offline block reserved (3..502); online numbering continues at 503');
SELECT pg_temp.expect_error(
  $q$INSERT INTO org.sequence_blocks (tenant_id, sequence_id, terminal_id, range_start, range_end)
     VALUES (app.current_tenant_id(), '41000000-0000-7000-8000-000000000001', '40000000-0000-7000-8000-000000000001', 100, 200)$q$,
  '23P01', 'T31 overlapping number blocks rejected');
SELECT pg_temp.ok(org.next_document_number('41000000-0000-7000-8000-000000000003') = 'PO-000001',
  'T32 yearly-reset PO sequence starts at 1 for the period');

\echo '--- Tax / FX'
SELECT pg_temp.ok(
  (SELECT rate FROM tax.rates_for('50000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002')) = 12,
  'T33 VAT 12% resolved for VATABLE in PH');
SELECT pg_temp.ok(finance.rate_at('USD','PHP','pos_tender') = 58.5
              AND round(finance.rate_at('PHP','USD','pos_tender'), 6) = round(1/58.5, 6),
  'T34 FX direct and inverse lookup');

\echo '--- Row metadata / sync'
DO $$
DECLARE v0 int; s0 bigint; v1 int; s1 bigint;
BEGIN
  SELECT version, change_seq INTO v0, s0 FROM catalog.products WHERE code = 'COLA330';
  UPDATE catalog.products SET short_name = 'Cola' WHERE code = 'COLA330';
  SELECT version, change_seq INTO v1, s1 FROM catalog.products WHERE code = 'COLA330';
  PERFORM pg_temp.ok(v1 = v0 + 1 AND s1 > s0, 'T35 update bumps version (optimistic lock) and change_seq (sync)');
END $$;

ROLLBACK;
\echo 'ALL TESTS PASSED'
