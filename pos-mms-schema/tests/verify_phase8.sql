-- =============================================================================
-- VERIFICATION SUITE — Phase 8 (platform console: provisioning, support
-- sessions, terminal numbering, device pairing tables)
--   psql -U app_platform -d posmms -f tests/verify_phase8.sql
-- Needs seed/01..03. Runs as app_platform (provisioning is platform-only) in
-- one transaction, rolled back.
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

CREATE FUNCTION pg_temp.raises(p_sql text, p_like text) RETURNS boolean
LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE p_sql;
  RETURN false;
EXCEPTION WHEN OTHERS THEN
  RETURN SQLERRM ILIKE p_like;
END $$;

\echo '--- Provisioning'
SELECT platform.provision_tenant('{"slug":"t8-cafe","name":"T8 Cafe","country_code":"PH","plan_code":"starter",
  "modules":["fnb"],"owner":{"email":"t8.owner@example.test","display_name":"T8 Owner","password_hash":"x"},
  "legal_entity":{"registered_name":"T8 Cafe Inc","tax_id":"111"},
  "location":{"code":"main","name":"Main"},"terminal":{"code":"pos-01","name":"Counter"}}') AS r \gset
SELECT (:'r'::jsonb ->> 'tenant_id')::uuid AS t, (:'r'::jsonb ->> 'terminal_id')::uuid AS term,
       (:'r'::jsonb ->> 'owner_membership_id')::uuid AS owner_m, (:'r'::jsonb ->> 'org_root_id')::uuid AS root \gset

SELECT pg_temp.ok(
  (SELECT count(*) FROM org.org_units WHERE tenant_id = :'t') = 3
  AND (SELECT count(*) FROM org.legal_entities WHERE tenant_id = :'t') = 1
  AND (SELECT count(*) FROM org.locations WHERE tenant_id = :'t') = 1
  AND (SELECT status FROM org.terminals WHERE tenant_id = :'t' AND id = :'term') = 'pending',
  'T801 provisioning builds root -> legal entity -> store with a pending terminal');

SELECT pg_temp.ok(
  (SELECT array_agg(module_code ORDER BY module_code) FROM platform.tenant_features WHERE tenant_id = :'t')
    = '{fiscal_ph_bir,fnb,loyalty}'
  AND (SELECT p.code::text FROM platform.tenant_subscriptions s JOIN platform.plans p ON p.id = s.plan_id
        WHERE s.tenant_id = :'t') = 'starter',
  'T802 modules = plan modules + requested modules; subscription created (trial -> trialing)');

SELECT pg_temp.ok(
  (SELECT count(*) FROM iam.role_permissions rp JOIN iam.roles r ON r.tenant_id = rp.tenant_id AND r.id = rp.role_id
    WHERE r.tenant_id = :'t' AND r.code = 'owner') = (SELECT count(*) FROM iam.permissions)
  AND EXISTS (SELECT 1 FROM iam.membership_roles mr JOIN iam.roles r ON r.tenant_id = mr.tenant_id AND r.id = mr.role_id
               WHERE mr.tenant_id = :'t' AND mr.membership_id = :'owner_m' AND r.code = 'owner' AND mr.org_unit_id = :'root')
  AND (SELECT count(*) FROM iam.roles WHERE tenant_id = :'t') = 6,
  'T803 owner holds every permission at the root; 6 template roles');

SELECT pg_temp.ok(
  (SELECT count(*) FROM org.document_sequences WHERE tenant_id = :'t') = 9
  AND (SELECT prefix FROM org.document_sequences WHERE tenant_id = :'t' AND scope_id = :'term' AND doc_type = 'sales_invoice')
      = 'SI-MAIN-POS-01-'
  AND (SELECT count(*) FROM sales.tender_types WHERE tenant_id = :'t') = 5
  AND (SELECT count(*) FROM pricing.discount_types WHERE tenant_id = :'t' AND is_statutory) = 2
  AND (SELECT rate FROM tax.tax_rates r JOIN tax.tax_categories c ON c.tenant_id = r.tenant_id AND c.id = r.tax_category_id
        WHERE r.tenant_id = :'t' AND c.code = 'VATABLE') = 12,
  'T804 numbering, tenders, PH statutory discounts and VAT 12% are in place');

SELECT org.ensure_terminal_sequences(:'term');
SELECT pg_temp.ok((SELECT count(*) FROM org.document_sequences WHERE tenant_id = :'t' AND scope_id = :'term') = 2,
  'T805 ensure_terminal_sequences is idempotent');

SELECT pg_temp.ok(
  pg_temp.raises($$SELECT platform.provision_tenant('{"slug":"t8-cafe","name":"x","country_code":"PH","owner":{"email":"a@b.c"}}')$$, '%already taken%')
  AND pg_temp.raises($$SELECT platform.provision_tenant('{"slug":"t8-two","name":"x","country_code":"PH","modules":["nope"],"owner":{"email":"a@b.c"}}')$$, '%unknown module%')
  AND pg_temp.raises($$SELECT platform.provision_tenant('{"slug":"T8 bad","name":"x","country_code":"PH","owner":{"email":"a@b.c"}}')$$, '%slug must be%')
  AND pg_temp.raises($$SELECT platform.provision_tenant('{"slug":"t8-three","name":"x","country_code":"ZZ","owner":{"email":"a@b.c"}}')$$, '%unsupported country%'),
  'T806 duplicate slug, unknown module, bad slug and unknown country are rejected');

SELECT platform.provision_tenant('{"slug":"t8-sg","name":"T8 SG","country_code":"SG","owner":{"email":"t8.owner@example.test"}}') AS r2 \gset
SELECT pg_temp.ok(
  (SELECT count(*) FROM iam.users WHERE email = 't8.owner@example.test') = 1
  AND (:'r2'::jsonb ->> 'owner_created')::boolean = false
  AND (SELECT base_currency FROM platform.tenants WHERE slug = 't8-sg') = 'SGD'
  AND NOT EXISTS (SELECT 1 FROM tax.fiscal_profiles f JOIN platform.tenants t ON t.id = f.tenant_id WHERE t.slug = 't8-sg'),
  'T807 an existing owner is reused across tenants; SG gets SGD and no BIR profile');

\echo '--- Support sessions'
SELECT * FROM platform.open_support_session(:'t', 'c0000000-0000-7000-8000-0000000000a1', 'T8 onboarding', 30) \gset s_
SELECT pg_temp.ok(
  (SELECT is_platform_support AND status = 'active' FROM iam.tenant_memberships WHERE tenant_id = :'t' AND id = :'s_membership_id')
  AND (SELECT valid_to > now() FROM iam.membership_roles WHERE tenant_id = :'t' AND membership_id = :'s_membership_id'),
  'T808 a support session creates a flagged membership with a time-boxed role at the root');

SELECT platform.end_support_session(:'s_id');
SELECT pg_temp.ok(
  (SELECT status FROM iam.tenant_memberships WHERE tenant_id = :'t' AND id = :'s_membership_id') = 'suspended'
  AND (SELECT ended_at IS NOT NULL FROM platform.support_sessions WHERE id = :'s_id'),
  'T809 ending the session suspends the membership');

SELECT * FROM platform.open_support_session(:'t', 'c0000000-0000-7000-8000-0000000000a1', 'second visit', 15) \gset s2_
SELECT pg_temp.ok(
  :'s2_membership_id' = :'s_membership_id'
  AND (SELECT status FROM iam.tenant_memberships WHERE tenant_id = :'t' AND id = :'s2_membership_id') = 'active'
  AND (SELECT count(*) FROM iam.membership_roles WHERE tenant_id = :'t' AND membership_id = :'s2_membership_id') = 1,
  'T810 a later session reuses the support membership and re-arms its role');

SELECT pg_temp.ok(
  pg_temp.raises(format($$SELECT platform.open_support_session(%L, 'c0000000-0000-7000-8000-000000000001', 'x', 30)$$,
                        'aaaaaaaa-0000-7000-8000-000000000001'), '%regular member%')
  AND pg_temp.raises(format($$SELECT platform.open_support_session(%L, 'c0000000-0000-7000-8000-0000000000a1', 'x', 2)$$, :'t'), '%5-480 minutes%'),
  'T811 regular members cannot open support sessions; session length is bounded');

\echo '--- Device pairing tables'
INSERT INTO iam.terminal_devices (tenant_id, terminal_id, name, key_prefix, key_hash)
VALUES (:'t', :'term', 'one', 'pk_dev_t8a', 'h1');
SELECT pg_temp.ok(
  pg_temp.raises(format($$INSERT INTO iam.terminal_devices (tenant_id, terminal_id, name, key_prefix, key_hash)
                          VALUES (%L, %L, 'two', 'pk_dev_t8b', 'h2')$$, :'t', :'term'), '%uq_terminal_devices_live%'),
  'T812 a terminal has at most one live device');

\echo '--- Site products (00023)'
SELECT set_config('app.tenant_id', :'t', true), set_config('app.location_ids', '*', true);
SELECT id AS loc, org_unit_id AS loc_unit FROM org.locations WHERE tenant_id = :'t' \gset
SELECT id AS pcs FROM catalog.uoms WHERE tenant_id = :'t' AND code = 'PCS' \gset
SELECT id AS vat FROM tax.tax_categories WHERE tenant_id = :'t' AND code = 'VATABLE' \gset
INSERT INTO catalog.products (tenant_id, owner_org_unit_id, code, name, base_uom_id, tax_category_id)
VALUES (:'t', :'root', 'T8TEA', 'Iced tea', :'pcs', :'vat') RETURNING id AS prod \gset
INSERT INTO catalog.product_variants (tenant_id, product_id, sku, is_default)
VALUES (:'t', :'prod', 'T8TEA', true) RETURNING id AS var \gset
SELECT max(change_seq) AS cursor0 FROM catalog.product_variants WHERE tenant_id = :'t' \gset

SELECT pg_temp.ok((SELECT is_available FROM catalog.site_products(:'loc') WHERE variant_id = :'var'),
  'T813 open assortment (default): a new product is available at every site');

INSERT INTO platform.tenant_settings (tenant_id, key, value) VALUES (:'t', 'catalog.ranged_by_default', 'false');
SELECT pg_temp.ok(NOT (SELECT is_available FROM catalog.site_products(:'loc') WHERE variant_id = :'var'),
  'T814 closed assortment: nothing is available until it is ranged');

INSERT INTO catalog.assortments (tenant_id, org_unit_id, variant_id, is_ranged) VALUES (:'t', :'loc_unit', :'var', true);
SELECT pg_temp.ok((SELECT is_available AND site_override_id IS NOT NULL FROM catalog.site_products(:'loc') WHERE variant_id = :'var'),
  'T815 ranging at the site makes it available there');

INSERT INTO catalog.assortments (tenant_id, org_unit_id, variant_id, is_sellable) VALUES (:'t', :'root', :'var', false);
SELECT pg_temp.ok(NOT (SELECT is_available FROM catalog.site_products(:'loc') WHERE variant_id = :'var')
  AND (SELECT is_ranged FROM catalog.site_products(:'loc') WHERE variant_id = :'var'),
  'T816 fields resolve independently: HQ stops selling while the site still carries it');

SELECT pg_temp.ok(EXISTS (SELECT 1 FROM catalog.availability_changes(:'loc', :'cursor0', 100) WHERE variant_id = :'var'),
  'T817 the availability feed reports assortment changes after the cursor');

\echo '--- Offline roster (00023)'
INSERT INTO iam.users (email, display_name) VALUES ('t8.cashier@example.test', 'T8 Cashier') RETURNING id AS cu \gset
INSERT INTO iam.users (email, display_name) VALUES ('t8.noroles@example.test', 'T8 No roles') RETURNING id AS nu \gset
INSERT INTO iam.tenant_memberships (tenant_id, user_id, employee_code) VALUES (:'t', :'cu', 'C8') RETURNING id AS cm \gset
INSERT INTO iam.tenant_memberships (tenant_id, user_id, employee_code) VALUES (:'t', :'nu', 'N8') RETURNING id AS nm \gset
INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id)
SELECT :'t', :'cm', id, :'loc_unit' FROM iam.roles WHERE tenant_id = :'t' AND code = 'cashier';
INSERT INTO iam.pos_credentials (tenant_id, membership_id, pin_hash) VALUES
  (:'t', :'cm', '$argon2id$x'), (:'t', :'nm', '$argon2id$y'), (:'t', :'s2_membership_id', '$argon2id$z');
UPDATE iam.tenant_memberships SET employee_code = 'SUP8' WHERE tenant_id = :'t' AND id = :'s2_membership_id';
SELECT pg_temp.ok(
  (SELECT array_agg(employee_code) FROM iam.offline_roster(:'loc')) = '{C8}'
  AND (SELECT 'sales.sell' = ANY (permissions) FROM iam.offline_roster(:'loc') WHERE membership_id = :'cm'),
  'T818 offline roster: PIN holders allowed at the site, with their site permissions; no-role and support members excluded');

ROLLBACK;
\echo 'Phase 8: all checks passed'
