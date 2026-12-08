-- =============================================================================
-- VERIFICATION SUITE — Phase 9 (subscription control: limits, add-ons,
-- lifecycle, manual payments, plan changes)
--   psql -U app_platform -d posmms -f tests/verify_phase9.sql
-- Needs seed/01..03. Runs as app_platform in one transaction, rolled back.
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

SELECT platform.provision_tenant('{"slug":"t9-shop","name":"T9 Shop","country_code":"PH","plan_code":"starter",
  "modules":["fnb"],"owner":{"email":"t9.owner@example.test","password_hash":"x"},
  "location":{"code":"s1","name":"Store 1"},"terminal":{"code":"pos-01"}}') AS r \gset
SELECT (:'r'::jsonb ->> 'tenant_id')::uuid AS t, (:'r'::jsonb ->> 'org_root_id')::uuid AS root \gset
SELECT set_config('app.tenant_id', :'t', true), set_config('app.location_ids', '*', true);
SELECT id AS le_unit FROM org.org_units WHERE tenant_id = :'t' AND unit_type = 'legal_entity' \gset
SELECT id AS loc1 FROM org.locations WHERE tenant_id = :'t' \gset

\echo '--- Provisioning snapshot'
SELECT pg_temp.ok(
  (SELECT s.status = 'trialing' AND s.price = 1499 AND s.addon_modules = '{fnb}'
          AND s.current_period_end BETWEEN now() + interval '29 days' AND now() + interval '31 days'
     FROM platform.tenant_subscriptions s WHERE s.tenant_id = :'t')
  AND EXISTS (SELECT 1 FROM platform.subscription_events WHERE tenant_id = :'t' AND event = 'created'),
  'T901 provisioning snapshots the plan price, uses its trial days and records extra modules as add-ons');

\echo '--- Limits'
-- starter: max_locations 3, max_terminals 6
CREATE FUNCTION pg_temp.add_store(p_t uuid, p_parent uuid, p_code text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE v_unit uuid := uuidv7();
BEGIN
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name) VALUES (p_t, v_unit, p_parent, 'location', p_code, p_code);
  INSERT INTO org.locations (tenant_id, org_unit_id, code, name, location_type, timezone, currency_code)
  VALUES (p_t, v_unit, p_code, p_code, 'store', 'Asia/Manila', 'PHP');
END $$;
SELECT pg_temp.add_store(:'t', :'le_unit', 'S2');
SELECT pg_temp.add_store(:'t', :'le_unit', 'S3');
SELECT pg_temp.ok(pg_temp.raises(format('SELECT pg_temp.add_store(%L, %L, %L)', :'t', :'le_unit', 'S4'), '%plan limit reached%3 stores%'),
  'T902 a 4th store is refused on a 3-store plan');

UPDATE org.locations SET status = 'closed' WHERE tenant_id = :'t' AND code = 'S3';
SELECT pg_temp.add_store(:'t', :'le_unit', 'S4');
SELECT pg_temp.ok(
  pg_temp.raises(format($$UPDATE org.locations SET status = 'active' WHERE tenant_id = %L AND code = 'S3'$$, :'t'), '%plan limit reached%'),
  'T903 closed stores do not count; reopening one is checked against the limit');

UPDATE platform.tenant_subscriptions SET limit_overrides = '{"max_locations": 5}' WHERE tenant_id = :'t' AND status = 'trialing';
UPDATE org.locations SET status = 'active' WHERE tenant_id = :'t' AND code = 'S3';
SELECT pg_temp.ok((SELECT count(*) FROM org.locations WHERE tenant_id = :'t' AND status <> 'closed') = 4,
  'T904 a per-tenant override raises the limit');

INSERT INTO org.terminals (tenant_id, location_id, code, name)
SELECT :'t', :'loc1', 'T' || g, 'T' || g FROM generate_series(2, 6) g;
SELECT pg_temp.ok(
  pg_temp.raises(format($$INSERT INTO org.terminals (tenant_id, location_id, code, name) VALUES (%L, %L, 'T7', 'T7')$$, :'t', :'loc1'),
                 '%plan limit reached%6 terminals%'),
  'T905 the terminal limit applies (6 on starter)');

\echo '--- Modules'
SELECT pg_temp.ok(
  pg_temp.raises(format($$INSERT INTO platform.tenant_features (tenant_id, module_code) VALUES (%L, 'lot_tracking')$$, :'t'),
                 '%not included in the subscription%'),
  'T906 a module outside plan + add-ons cannot be switched on');
UPDATE platform.tenant_subscriptions SET addon_modules = addon_modules || '{lot_tracking}' WHERE tenant_id = :'t' AND status = 'trialing';
INSERT INTO platform.tenant_features (tenant_id, module_code) VALUES (:'t', 'lot_tracking');
SELECT pg_temp.ok(EXISTS (SELECT 1 FROM platform.tenant_features WHERE tenant_id = :'t' AND module_code = 'lot_tracking'),
  'T907 ...and can once it is an add-on');

\echo '--- Lifecycle'
UPDATE platform.tenant_subscriptions SET current_period_start = now() - interval '31 days', current_period_end = now() - interval '1 day'
 WHERE tenant_id = :'t' AND status = 'trialing';
SELECT platform.run_subscription_lifecycle() AS lc1 \gset
SELECT pg_temp.ok(
  (SELECT status FROM platform.tenant_subscriptions WHERE tenant_id = :'t' ORDER BY created_at DESC LIMIT 1) = 'past_due'
  AND (SELECT status FROM platform.tenants WHERE id = :'t') = 'trial',
  'T908 an ended trial becomes past_due; the tenant keeps working during grace');

UPDATE platform.tenant_subscriptions SET current_period_start = now() - interval '38 days', current_period_end = now() - interval '8 days'
 WHERE tenant_id = :'t' AND status = 'past_due';
SELECT platform.run_subscription_lifecycle();
SELECT pg_temp.ok(
  (SELECT status FROM platform.tenant_subscriptions WHERE tenant_id = :'t' ORDER BY created_at DESC LIMIT 1) = 'expired'
  AND (SELECT status = 'suspended' AND suspended_reason = 'billing' FROM platform.tenants WHERE id = :'t'),
  'T909 past grace (7 days) the subscription expires and the tenant is suspended for billing');

SELECT platform.record_subscription_payment(:'t', 1499, 'PHP', 1, 'bank_transfer', 'BDO-123', NULL, NULL, NULL) AS pay \gset
SELECT pg_temp.ok(
  (SELECT status = 'active' AND current_period_end BETWEEN now() + interval '27 days' AND now() + interval '32 days'
     FROM platform.tenant_subscriptions WHERE tenant_id = :'t' ORDER BY created_at DESC LIMIT 1)
  AND (SELECT status = 'active' AND suspended_reason IS NULL FROM platform.tenants WHERE id = :'t')
  AND (SELECT period_end > period_start FROM platform.subscription_payments WHERE tenant_id = :'t' AND id = :'pay'),
  'T910 a payment revives the expired subscription for one period and lifts the suspension');

SELECT platform.record_subscription_payment(:'t', 2998, 'PHP', 2, 'card', 'CARD-9', NULL, NULL, NULL);
SELECT pg_temp.ok(
  (SELECT current_period_end BETWEEN now() + interval '85 days' AND now() + interval '95 days'
     FROM platform.tenant_subscriptions WHERE tenant_id = :'t' ORDER BY created_at DESC LIMIT 1),
  'T911 an early payment extends from the current end, not from today');

UPDATE platform.tenants SET status = 'suspended', suspended_reason = 'manual' WHERE id = :'t';
SELECT platform.record_subscription_payment(:'t', 1499, 'PHP', 1, 'cash', NULL, NULL, NULL, NULL);
SELECT pg_temp.ok((SELECT status FROM platform.tenants WHERE id = :'t') = 'suspended',
  'T912 a payment never lifts a manual suspension');
UPDATE platform.tenants SET status = 'active', suspended_reason = NULL WHERE id = :'t';

\echo '--- Cancel / reactivate / change plan'
SELECT platform.cancel_subscription(:'t', true, 'closing the shop', NULL);
SELECT platform.reactivate_subscription(:'t', NULL, NULL);
SELECT pg_temp.ok(NOT (SELECT cancel_at_period_end FROM platform.tenant_subscriptions WHERE tenant_id = :'t' ORDER BY created_at DESC LIMIT 1),
  'T913 a scheduled cancellation can be undone');

SELECT platform.cancel_subscription(:'t', true, 'closing the shop', NULL);
UPDATE platform.tenant_subscriptions SET current_period_start = now() - interval '200 days', current_period_end = now() - interval '1 minute'
 WHERE tenant_id = :'t' AND status IN ('trialing','active','past_due');
SELECT platform.run_subscription_lifecycle();
SELECT pg_temp.ok(
  (SELECT status FROM platform.tenant_subscriptions WHERE tenant_id = :'t' ORDER BY created_at DESC LIMIT 1) = 'cancelled'
  AND (SELECT suspended_reason FROM platform.tenants WHERE id = :'t') = 'cancelled',
  'T914 at period end a scheduled cancellation cancels and suspends');

SELECT platform.reactivate_subscription(:'t', NULL, NULL);
SELECT platform.change_plan(:'t', 'growth', NULL, NULL, NULL) AS newsub \gset
SELECT pg_temp.ok(
  (SELECT count(*) FROM platform.tenant_subscriptions WHERE tenant_id = :'t' AND status IN ('trialing','active','past_due')) = 1
  AND (SELECT p.code::text = 'growth' AND s.addon_modules @> '{fnb,lot_tracking}' AND s.price = 4999
         FROM platform.tenant_subscriptions s JOIN platform.plans p ON p.id = s.plan_id WHERE s.tenant_id = :'t' AND s.id = :'newsub')
  AND (SELECT status FROM platform.tenants WHERE id = :'t') = 'active',
  'T915 a plan change keeps one live subscription and carries add-ons; reactivation lifts the suspension');

SELECT pg_temp.ok(
  (SELECT array_agg(event ORDER BY created_at) FROM platform.subscription_events WHERE tenant_id = :'t')
    @> '{created,past_due,expired,payment,cancel_scheduled,reactivated,cancelled,plan_changed}',
  'T916 every step is in the subscription history');

ROLLBACK;
\echo 'Phase 9: all checks passed'
