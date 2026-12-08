-- =============================================================================
-- DEMO SEED — run AFTER migrations.
--   Part 1 as app_platform (tenant provisioning, global users)
--   Part 2 as app_user     (tenant data, through RLS exactly like the API)
-- Fixed UUIDs keep the tests readable. Hierarchy:
--
--   DEMO (root)
--    └─ BRAND_A (brand)
--        └─ NCR (region)
--            ├─ LE_HQ   Demo Retail Corp  (legal_entity, corporate)
--            │   ├─ STORE_001  (store)      ── terminal POS-01
--            │   └─ WH_01      (warehouse)
--            └─ LE_FR   XYZ Franchise Inc (legal_entity, franchise)
--                └─ STORE_014  (store)      ── terminal POS-01
-- =============================================================================

\set ON_ERROR_STOP on
\connect - app_platform

INSERT INTO platform.plans (id, code, name, limits, included_modules) VALUES
  ('e0000000-0000-7000-8000-000000000001', 'growth', 'Growth',
   '{"max_locations":50,"max_terminals":200}', '{retail_core,fnb,lot_tracking,franchise,multi_currency,fiscal_ph_bir}');

INSERT INTO platform.tenants (id, slug, name, status, country_code, base_currency, default_timezone) VALUES
  ('aaaaaaaa-0000-7000-8000-000000000001', 'demo-group', 'Demo Group', 'active', 'PH', 'PHP', 'Asia/Manila'),
  ('bbbbbbbb-0000-7000-8000-000000000001', 'other-co',   'Other Co',   'active', 'SG', 'SGD', 'Asia/Singapore');

INSERT INTO iam.users (id, email, display_name, password_hash) VALUES
  ('c0000000-0000-7000-8000-000000000001', 'owner@demo.test',   'Olivia Owner',   'argon2id$placeholder'),
  ('c0000000-0000-7000-8000-000000000002', 'cashier@xyz.test',  'Carlo Cashier',  'argon2id$placeholder'),
  ('c0000000-0000-7000-8000-000000000003', 'admin@other.test',  'Other Admin',    'argon2id$placeholder');

-- ---------------------------------------------------------------- tenant A --
\connect - app_user
BEGIN;
SET LOCAL app.tenant_id = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id   = 'c0000000-0000-7000-8000-000000000001';

INSERT INTO platform.tenant_settings (tenant_id, key, value) VALUES
  (app.current_tenant_id(), 'inventory.allow_negative_stock', 'true'),
  (app.current_tenant_id(), 'pos.receipt_block_size', '500');

-- Org tree (path/depth filled by trigger)
INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name, ownership_type) VALUES
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000001', NULL, 'root', 'DEMO', 'Demo Group', NULL),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000001', 'brand', 'BRAND_A', 'Brand A', NULL),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000003', '10000000-0000-7000-8000-000000000002', 'region', 'NCR', 'Metro Manila', NULL),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000004', '10000000-0000-7000-8000-000000000003', 'legal_entity', 'LE_HQ', 'Demo Retail Corp', 'corporate'),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000005', '10000000-0000-7000-8000-000000000004', 'location', 'STORE_001', 'Store 001 Makati', NULL),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000006', '10000000-0000-7000-8000-000000000004', 'location', 'WH_01', 'Warehouse Pasig', NULL),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000007', '10000000-0000-7000-8000-000000000003', 'legal_entity', 'LE_FR', 'XYZ Franchise Inc', 'franchise'),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000008', '10000000-0000-7000-8000-000000000007', 'location', 'STORE_014', 'Store 014 QC (franchise)', NULL);

-- Tax + fiscal
INSERT INTO tax.jurisdictions (tenant_id, id, country_code, code, name) VALUES
  (app.current_tenant_id(), '50000000-0000-7000-8000-000000000001', 'PH', 'PH', 'Philippines');
INSERT INTO tax.tax_categories (tenant_id, id, code, name) VALUES
  (app.current_tenant_id(), '50000000-0000-7000-8000-000000000002', 'VATABLE', 'VATable goods'),
  (app.current_tenant_id(), '50000000-0000-7000-8000-000000000003', 'VAT_EXEMPT', 'VAT-exempt goods');
INSERT INTO tax.tax_rates (tenant_id, jurisdiction_id, tax_category_id, tax_code, name, rate, report_bucket, valid_from) VALUES
  (app.current_tenant_id(), '50000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', 'VAT', 'VAT 12%', 12, 'vatable', '2005-11-01'),
  (app.current_tenant_id(), '50000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000003', 'VAT', 'VAT Exempt', 0, 'vat_exempt', '2005-11-01');
INSERT INTO tax.fiscal_profiles (tenant_id, id, country_code, code, name, rules) VALUES
  (app.current_tenant_id(), '50000000-0000-7000-8000-000000000004', 'PH', 'PH_BIR', 'Philippines BIR',
   '{"receipt_doc_type":"sales_invoice","receipt_reset":"never","requires_terminal_permit":true,
     "accumulated_grand_total":true,"x_reading":true,"z_reading":true,"void_requires_reason":true,
     "show_vat_breakdown":["vatable","vat_exempt","zero_rated","vat_amount"]}');

INSERT INTO org.legal_entities (tenant_id, id, org_unit_id, registered_name, tax_id, country_code, functional_currency, fiscal_profile_id) VALUES
  (app.current_tenant_id(), '20000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000004', 'Demo Retail Corp', '000-111-222-000', 'PH', 'PHP', '50000000-0000-7000-8000-000000000004'),
  (app.current_tenant_id(), '20000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000007', 'XYZ Franchise Inc', '000-333-444-000', 'PH', 'PHP', '50000000-0000-7000-8000-000000000004');

-- legal_entity_id omitted on purpose: derived from the tree.
INSERT INTO org.locations (tenant_id, id, org_unit_id, code, name, location_type, timezone, currency_code, tax_jurisdiction_id) VALUES
  (app.current_tenant_id(), '30000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000005', 'STORE_001', 'Store 001 Makati', 'store', 'Asia/Manila', 'PHP', '50000000-0000-7000-8000-000000000001'),
  (app.current_tenant_id(), '30000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000006', 'WH_01', 'Warehouse Pasig', 'warehouse', 'Asia/Manila', 'PHP', '50000000-0000-7000-8000-000000000001'),
  (app.current_tenant_id(), '30000000-0000-7000-8000-000000000003', '10000000-0000-7000-8000-000000000008', 'STORE_014', 'Store 014 QC', 'store', 'Asia/Manila', 'PHP', '50000000-0000-7000-8000-000000000001');

INSERT INTO org.terminals (tenant_id, id, location_id, code, name, status, fiscal_permit_no, fiscal_machine_id) VALUES
  (app.current_tenant_id(), '40000000-0000-7000-8000-000000000001', '30000000-0000-7000-8000-000000000001', 'POS-01', 'Store 001 Lane 1', 'active', 'PTU-0001', 'MIN-0001'),
  (app.current_tenant_id(), '40000000-0000-7000-8000-000000000002', '30000000-0000-7000-8000-000000000003', 'POS-01', 'Store 014 Lane 1', 'active', 'PTU-0014', 'MIN-0014');

-- Gapless receipt numbering per terminal (BIR: never resets).
INSERT INTO org.document_sequences (tenant_id, id, scope_type, scope_id, doc_type, prefix, padding, reset_policy, timezone) VALUES
  (app.current_tenant_id(), '41000000-0000-7000-8000-000000000001', 'terminal', '40000000-0000-7000-8000-000000000001', 'sales_invoice', 'SI-001-', 10, 'never', 'Asia/Manila'),
  (app.current_tenant_id(), '41000000-0000-7000-8000-000000000002', 'terminal', '40000000-0000-7000-8000-000000000002', 'sales_invoice', 'SI-014-', 10, 'never', 'Asia/Manila'),
  (app.current_tenant_id(), '41000000-0000-7000-8000-000000000003', 'legal_entity', '20000000-0000-7000-8000-000000000001', 'purchase_order', 'PO-', 6, 'yearly', 'Asia/Manila');

-- IAM: roles + scoped memberships
INSERT INTO iam.roles (tenant_id, id, code, name, is_system) VALUES
  (app.current_tenant_id(), 'd0000000-0000-7000-8000-000000000001', 'owner',   'Owner',   true),
  (app.current_tenant_id(), 'd0000000-0000-7000-8000-000000000002', 'cashier', 'Cashier', true);
INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT app.current_tenant_id(), 'd0000000-0000-7000-8000-000000000001', code FROM iam.permissions;
INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code) VALUES
  (app.current_tenant_id(), 'd0000000-0000-7000-8000-000000000002', 'sales.sell'),
  (app.current_tenant_id(), 'd0000000-0000-7000-8000-000000000002', 'cash.open_close'),
  (app.current_tenant_id(), 'd0000000-0000-7000-8000-000000000002', 'catalog.view');
INSERT INTO iam.tenant_memberships (tenant_id, id, user_id, employee_code, default_location_id) VALUES
  (app.current_tenant_id(), 'd1000000-0000-7000-8000-000000000001', 'c0000000-0000-7000-8000-000000000001', 'E0001', NULL),
  (app.current_tenant_id(), 'd1000000-0000-7000-8000-000000000002', 'c0000000-0000-7000-8000-000000000002', 'F0101', '30000000-0000-7000-8000-000000000003');
INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id) VALUES
  (app.current_tenant_id(), 'd1000000-0000-7000-8000-000000000001', 'd0000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001'),  -- owner @ root
  (app.current_tenant_id(), 'd1000000-0000-7000-8000-000000000002', 'd0000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000007'); -- cashier @ franchisee subtree

-- Catalog -------------------------------------------------------------------
INSERT INTO catalog.uoms (tenant_id, id, code, name, uom_class, decimals, class_factor) VALUES
  (app.current_tenant_id(), '60000000-0000-7000-8000-000000000001', 'PCS',  'Piece',     'count',  0, 1),
  (app.current_tenant_id(), '60000000-0000-7000-8000-000000000002', 'KG',   'Kilogram',  'weight', 3, 1000),
  (app.current_tenant_id(), '60000000-0000-7000-8000-000000000003', 'G',    'Gram',      'weight', 0, 1),
  (app.current_tenant_id(), '60000000-0000-7000-8000-000000000004', 'CASE', 'Case',      'count',  0, NULL);

INSERT INTO catalog.categories (tenant_id, id, owner_org_unit_id, parent_id, code, name, i18n) VALUES
  (app.current_tenant_id(), '70000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', NULL, 'BEV', 'Beverages', '{"name":{"fil":"Inumin"}}'),
  (app.current_tenant_id(), '70000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000001', '70000000-0000-7000-8000-000000000001', 'BEV_SOFT', 'Soft Drinks', '{}'),
  (app.current_tenant_id(), '70000000-0000-7000-8000-000000000003', '10000000-0000-7000-8000-000000000001', NULL, 'FOOD', 'Food', '{}'),
  (app.current_tenant_id(), '70000000-0000-7000-8000-000000000004', '10000000-0000-7000-8000-000000000001', NULL, 'APPAREL', 'Apparel', '{}');

INSERT INTO catalog.attributes (tenant_id, id, code, name, is_variant_axis) VALUES
  (app.current_tenant_id(), '71000000-0000-7000-8000-000000000001', 'color', 'Color', true),
  (app.current_tenant_id(), '71000000-0000-7000-8000-000000000002', 'size',  'Size',  true);
INSERT INTO catalog.attribute_options (tenant_id, id, attribute_id, code, value) VALUES
  (app.current_tenant_id(), '72000000-0000-7000-8000-000000000001', '71000000-0000-7000-8000-000000000001', 'RED', 'Red'),
  (app.current_tenant_id(), '72000000-0000-7000-8000-000000000002', '71000000-0000-7000-8000-000000000001', 'BLUE', 'Blue'),
  (app.current_tenant_id(), '72000000-0000-7000-8000-000000000003', '71000000-0000-7000-8000-000000000002', 'M', 'Medium'),
  (app.current_tenant_id(), '72000000-0000-7000-8000-000000000004', '71000000-0000-7000-8000-000000000002', 'L', 'Large');

-- Products (all HQ-owned at root unless noted)
INSERT INTO catalog.products (tenant_id, id, owner_org_unit_id, code, name, category_id, product_type, inventory_mode, tracking_mode, base_uom_id, tax_category_id, has_variants, shelf_life_days) VALUES
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'COLA330', 'Cola 330ml can', '70000000-0000-7000-8000-000000000002', 'standard', 'stocked', 'lot', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', false, 365),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000001', 'TSHIRT', 'Basic T-Shirt', '70000000-0000-7000-8000-000000000004', 'standard', 'stocked', 'none', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', true, NULL),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000003', '10000000-0000-7000-8000-000000000001', 'BURGER', 'Classic Burger', '70000000-0000-7000-8000-000000000003', 'recipe', 'recipe', 'none', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', false, NULL),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000004', '10000000-0000-7000-8000-000000000001', 'BUN', 'Burger bun', '70000000-0000-7000-8000-000000000003', 'standard', 'stocked', 'lot', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', false, 5),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000005', '10000000-0000-7000-8000-000000000001', 'PATTY', 'Beef patty', '70000000-0000-7000-8000-000000000003', 'standard', 'stocked', 'lot', '60000000-0000-7000-8000-000000000002', '50000000-0000-7000-8000-000000000002', false, 90),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000006', '10000000-0000-7000-8000-000000000001', 'COMBO1', 'Burger + Cola combo', '70000000-0000-7000-8000-000000000003', 'bundle', 'components', 'none', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', false, NULL),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000007', '10000000-0000-7000-8000-000000000001', 'MILKTEA', 'Milk Tea', '70000000-0000-7000-8000-000000000001', 'recipe', 'recipe', 'none', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', false, NULL),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000008', '10000000-0000-7000-8000-000000000001', 'PEARLS', 'Tapioca pearls', '70000000-0000-7000-8000-000000000001', 'modifier', 'stocked', 'none', '60000000-0000-7000-8000-000000000003', '50000000-0000-7000-8000-000000000002', false, NULL),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000009', '10000000-0000-7000-8000-000000000001', 'DELIVFEE', 'Delivery fee', NULL, 'fee', 'none', 'none', '60000000-0000-7000-8000-000000000001', '50000000-0000-7000-8000-000000000002', false, NULL);

INSERT INTO catalog.product_variants (tenant_id, id, product_id, sku, variant_label, is_default) VALUES
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000001', '80000000-0000-7000-8000-000000000001', 'COLA330', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000002', '80000000-0000-7000-8000-000000000002', 'TSHIRT-RED-M', 'Red / M', true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000003', '80000000-0000-7000-8000-000000000002', 'TSHIRT-BLU-L', 'Blue / L', false),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000004', '80000000-0000-7000-8000-000000000003', 'BURGER', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000005', '80000000-0000-7000-8000-000000000004', 'BUN', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000006', '80000000-0000-7000-8000-000000000005', 'PATTY', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000007', '80000000-0000-7000-8000-000000000006', 'COMBO1', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000008', '80000000-0000-7000-8000-000000000007', 'MILKTEA', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000009', '80000000-0000-7000-8000-000000000008', 'PEARLS', NULL, true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000010', '80000000-0000-7000-8000-000000000009', 'DELIVFEE', NULL, true);

INSERT INTO catalog.variant_option_values (tenant_id, variant_id, attribute_id, option_id) VALUES
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000002', '71000000-0000-7000-8000-000000000001', '72000000-0000-7000-8000-000000000001'),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000002', '71000000-0000-7000-8000-000000000002', '72000000-0000-7000-8000-000000000003'),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000003', '71000000-0000-7000-8000-000000000001', '72000000-0000-7000-8000-000000000002'),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000003', '71000000-0000-7000-8000-000000000002', '72000000-0000-7000-8000-000000000004');

INSERT INTO catalog.product_uoms (tenant_id, product_id, uom_id, factor_to_base, is_default_sales, is_default_purchase) VALUES
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 1,  true,  false),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000004', 24, false, true);

INSERT INTO catalog.barcodes (tenant_id, variant_id, uom_id, barcode, barcode_type, is_primary) VALUES
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000001', NULL, '4800000000017', 'EAN13', true),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000004', '14800000000014', 'CODE128', false);

INSERT INTO catalog.bundle_components (tenant_id, bundle_variant_id, component_variant_id, uom_id, qty, revenue_share_pct) VALUES
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000007', '90000000-0000-7000-8000-000000000004', '60000000-0000-7000-8000-000000000001', 1, 75),
  (app.current_tenant_id(), '90000000-0000-7000-8000-000000000007', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 1, 25);

INSERT INTO catalog.recipes (tenant_id, id, variant_id, yield_uom_id) VALUES
  (app.current_tenant_id(), '91000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000004', '60000000-0000-7000-8000-000000000001');
INSERT INTO catalog.recipe_components (tenant_id, recipe_id, component_variant_id, qty, uom_id, waste_pct) VALUES
  (app.current_tenant_id(), '91000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000005', 1,   '60000000-0000-7000-8000-000000000001', 0),
  (app.current_tenant_id(), '91000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000006', 120, '60000000-0000-7000-8000-000000000003', 2);

INSERT INTO catalog.modifier_groups (tenant_id, id, owner_org_unit_id, code, name, min_select, max_select) VALUES
  (app.current_tenant_id(), '92000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'SUGAR', 'Sugar level', 1, 1),
  (app.current_tenant_id(), '92000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000001', 'ADDONS', 'Add-ons', 0, 3);
INSERT INTO catalog.modifier_options (tenant_id, id, modifier_group_id, code, name, variant_id, qty, price_delta, is_default) VALUES
  (app.current_tenant_id(), '93000000-0000-7000-8000-000000000001', '92000000-0000-7000-8000-000000000001', 'S50',  '50% sugar', NULL, 1, 0, true),
  (app.current_tenant_id(), '93000000-0000-7000-8000-000000000002', '92000000-0000-7000-8000-000000000001', 'S100', '100% sugar', NULL, 1, 0, false),
  (app.current_tenant_id(), '93000000-0000-7000-8000-000000000003', '92000000-0000-7000-8000-000000000002', 'PEARL', 'Pearls', '90000000-0000-7000-8000-000000000009', 30, 15, false);
INSERT INTO catalog.product_modifier_groups (tenant_id, product_id, modifier_group_id, sort_order) VALUES
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000007', '92000000-0000-7000-8000-000000000001', 1),
  (app.current_tenant_id(), '80000000-0000-7000-8000-000000000007', '92000000-0000-7000-8000-000000000002', 2);

-- Pricing -------------------------------------------------------------------
INSERT INTO pricing.price_lists (tenant_id, id, owner_org_unit_id, code, name, currency_code, prices_include_tax) VALUES
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'HQ_RETAIL', 'HQ Retail PHP', 'PHP', true),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000007', 'XYZ_LOCAL', 'XYZ Franchise local prices', 'PHP', true);
INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel, priority) VALUES
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'any', 0),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000002', '10000000-0000-7000-8000-000000000007', 'pos', 0);
INSERT INTO pricing.price_list_items (tenant_id, price_list_id, variant_id, uom_id, min_qty, price, valid_from) VALUES
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 1,  35.00, '2026-01-01'),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 6,  33.00, '2026-01-01'),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000004', 1, 780.00, '2026-01-01'),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000004', '60000000-0000-7000-8000-000000000001', 1, 120.00, '2026-01-01'),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000001', '90000000-0000-7000-8000-000000000008', '60000000-0000-7000-8000-000000000001', 1,  95.00, '2026-01-01'),
  (app.current_tenant_id(), 'a1000000-0000-7000-8000-000000000002', '90000000-0000-7000-8000-000000000001', '60000000-0000-7000-8000-000000000001', 1,  38.00, '2026-01-01');

INSERT INTO pricing.discount_types (tenant_id, owner_org_unit_id, code, name, calc_method, default_value, base, tax_effect, is_statutory, excludes_promotions, capture_fields, fiscal_profile_id) VALUES
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000001', 'SC',  'Senior Citizen', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
   '[{"key":"id_no","label":"OSCA ID","required":true},{"key":"name","label":"Name","required":true}]', '50000000-0000-7000-8000-000000000004'),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000001', 'PWD', 'Person with Disability', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
   '[{"key":"id_no","label":"PWD ID","required":true},{"key":"name","label":"Name","required":true}]', '50000000-0000-7000-8000-000000000004'),
  (app.current_tenant_id(), '10000000-0000-7000-8000-000000000001', 'MANUAL10', 'Manager 10%', 'percent', 10, 'price_incl_tax', 'none', false, false, '[]', NULL);

INSERT INTO pricing.promotions (tenant_id, id, owner_org_unit_id, code, name, promo_type, conditions, rewards, starts_at, status) VALUES
  (app.current_tenant_id(), 'a2000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000001', 'COLA_B2T1', 'Cola buy 2 take 1', 'buy_x_get_y',
   '{"buy_qty":2}', '{"get_qty":1,"percent_off":100}', '2026-11-01', 'active');
INSERT INTO pricing.promotion_targets (tenant_id, promotion_id, target_role, target_type, target_id) VALUES
  (app.current_tenant_id(), 'a2000000-0000-7000-8000-000000000001', 'both', 'variant', '90000000-0000-7000-8000-000000000001');
INSERT INTO pricing.promotion_assignments (tenant_id, promotion_id, org_unit_id, channel) VALUES
  (app.current_tenant_id(), 'a2000000-0000-7000-8000-000000000001', '10000000-0000-7000-8000-000000000003', 'pos');

INSERT INTO finance.exchange_rates (tenant_id, base_currency, quote_currency, rate_type, rate, valid_from, source) VALUES
  (app.current_tenant_id(), 'USD', 'PHP', 'pos_tender', 58.50, '2026-11-01', 'manual');
COMMIT;

-- ---------------------------------------------------------------- tenant B --
BEGIN;
SET LOCAL app.tenant_id = 'bbbbbbbb-0000-7000-8000-000000000001';
INSERT INTO org.org_units (tenant_id, id, unit_type, code, name) VALUES
  (app.current_tenant_id(), '1b000000-0000-7000-8000-000000000001', 'root', 'OTHER', 'Other Co');
INSERT INTO catalog.uoms (tenant_id, id, code, name, uom_class, class_factor) VALUES
  (app.current_tenant_id(), '6b000000-0000-7000-8000-000000000001', 'PCS', 'Piece', 'count', 1);
INSERT INTO tax.tax_categories (tenant_id, id, code, name) VALUES
  (app.current_tenant_id(), '5b000000-0000-7000-8000-000000000001', 'GST', 'GST standard');
COMMIT;
