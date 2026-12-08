-- =============================================================================
-- VERIFICATION SUITE — Phase 5 (integration + audit)
--   psql -U app_user -d posmms -f tests/verify_phase5.sql
-- Runs as app_user in one transaction, rolled back.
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

SET LOCAL app.tenant_id    = 'aaaaaaaa-0000-7000-8000-000000000001';
SET LOCAL app.user_id      = 'c0000000-0000-7000-8000-000000000001';
SET LOCAL app.location_ids = '*';
SET LOCAL app.request_id   = 'req-test-1';
SET LOCAL app.client_ip    = '10.1.2.3';

\echo '--- Audit'
UPDATE pricing.price_list_items SET valid_to = now() + interval '30 days'
 WHERE price_list_id = 'a1000000-0000-7000-8000-000000000001' AND variant_id = '90000000-0000-7000-8000-000000000004';
SELECT pg_temp.ok((SELECT count(*) = 1 AND bool_and(action = 'update' AND actor_user_id = 'c0000000-0000-7000-8000-000000000001'
                          AND request_id = 'req-test-1' AND ip = '10.1.2.3'
                          AND after ? 'valid_to' AND NOT after ? 'version' AND before -> 'valid_to' = 'null'::jsonb)
                     FROM audit.audit_log WHERE entity_type = 'pricing.price_list_items' AND request_id = 'req-test-1'),
  'T501 price change audited: who, from where, request id, changed columns only (before/after)');
UPDATE pricing.price_list_items SET valid_to = valid_to
 WHERE price_list_id = 'a1000000-0000-7000-8000-000000000001' AND variant_id = '90000000-0000-7000-8000-000000000004';
SELECT pg_temp.ok((SELECT count(*) FROM audit.audit_log WHERE entity_type = 'pricing.price_list_items' AND request_id = 'req-test-1') = 1,
  'T502 an update that changes nothing (only version bump) is not logged');
INSERT INTO iam.roles (tenant_id, id, code, name) VALUES
  (app.current_tenant_id(), 'f7000000-0000-7000-8000-000000000001', 'AUDITOR', 'Auditor');
DELETE FROM iam.roles WHERE id = 'f7000000-0000-7000-8000-000000000001';
SELECT pg_temp.ok((SELECT array_agg(action ORDER BY occurred_at, id) FROM audit.audit_log
                    WHERE entity_type = 'iam.roles' AND entity_id = 'f7000000-0000-7000-8000-000000000001') = '{insert,delete}',
  'T503 inserts and deletes of roles are audited');
SELECT pg_temp.expect_error($q$UPDATE audit.audit_log SET ip = 'x'$q$, '42501', 'T504 app_user cannot modify the audit log');
SELECT pg_temp.expect_error($q$DELETE FROM audit.audit_log$q$, '42501', 'T505 app_user cannot delete the audit log');

\echo '--- Tombstones'
SELECT max(change_seq) AS put_seq FROM catalog.products \gset
DELETE FROM iam.role_permissions WHERE role_id = 'd0000000-0000-7000-8000-000000000002' AND permission_code = 'catalog.view';
SELECT pg_temp.ok((SELECT count(*) = 1 AND bool_and(row_key = '{"role_id":"d0000000-0000-7000-8000-000000000002","permission_code":"catalog.view"}'::jsonb
                          AND change_seq > :put_seq)
                     FROM integration.sync_tombstones WHERE table_name = 'iam.role_permissions'),
  'T506 deleting a join row writes a tombstone with a fresh change_seq for terminal sync');

\echo '--- External refs, idempotency keys'
INSERT INTO integration.external_refs (tenant_id, system, entity_type, entity_id, external_id) VALUES
  (app.current_tenant_id(), 'shopify', 'variant', '90000000-0000-7000-8000-000000000001', 'gid://shopify/Variant/1');
SELECT pg_temp.expect_error($q$INSERT INTO integration.external_refs (tenant_id, system, entity_type, entity_id, external_id)
  VALUES (app.current_tenant_id(), 'SHOPIFY', 'variant', '90000000-0000-7000-8000-000000000002', 'gid://shopify/Variant/1')$q$,
  '23505', 'T507 an external id maps to one entity per system (case-insensitive system)');
INSERT INTO integration.idempotency_keys (tenant_id, key, request_hash, method, path)
VALUES (app.current_tenant_id(), 'idem-key-0001', 'abc', 'POST', '/api/v1/x');
SELECT pg_temp.expect_error($q$INSERT INTO integration.idempotency_keys (tenant_id, key, request_hash, method, path)
  VALUES (app.current_tenant_id(), 'idem-key-0001', 'def', 'POST', '/api/v1/x')$q$,
  '23505', 'T508 an idempotency key is unique per tenant');

\echo '--- Outbox -> webhook deliveries'
INSERT INTO integration.webhook_subscriptions (tenant_id, id, name, url, event_types, secret_ciphertext) VALUES
  (app.current_tenant_id(), 'f8000000-0000-7000-8000-000000000001', 'erp', 'https://erp.example.test/hook', '{sale.*}', 'x'),
  (app.current_tenant_id(), 'f8000000-0000-7000-8000-000000000002', 'stock', 'https://wms.example.test/hook', '{purchasing.received}', 'x');
SELECT app.emit_event('sale', uuidv7(), 'sale.completed', '{"total": 10}');
SELECT app.emit_event('sale', uuidv7(), 'sale.voided', '{"total": 10}');
SELECT integration.dispatch_outbox(100) AS dispatched \gset
SELECT pg_temp.ok(:dispatched >= 2
              AND (SELECT count(*) FROM integration.webhook_deliveries WHERE subscription_id = 'f8000000-0000-7000-8000-000000000001') = 2
              AND (SELECT count(*) FROM integration.webhook_deliveries WHERE subscription_id = 'f8000000-0000-7000-8000-000000000002') = 0
              AND NOT EXISTS (SELECT 1 FROM integration.outbox_events WHERE published_at IS NULL),
  'T509 dispatch fans events out to matching subscriptions (sale.* wildcard) and marks them published');
SELECT integration.record_delivery(tenant_id, created_at, id, false, 500, 'boom', 12, 'HTTP 500')
  FROM integration.webhook_deliveries WHERE event_type = 'sale.completed';
SELECT pg_temp.ok((SELECT status = 'failed' AND attempts = 1 AND next_retry_at > now() + interval '25 seconds'
                     FROM integration.webhook_deliveries WHERE event_type = 'sale.completed')
              AND (SELECT failure_count = 1 FROM integration.webhook_subscriptions WHERE id = 'f8000000-0000-7000-8000-000000000001'),
  'T510 a failed delivery is rescheduled with backoff and counted on the subscription');

\echo '--- Business events'
SELECT sales.open_cash_session('40000000-0000-7000-8000-000000000001', 100);
SELECT sales.cash_operation(id, 'pay_out', 10, 'supplies') FROM sales.cash_sessions WHERE status = 'open'
   AND terminal_id = '40000000-0000-7000-8000-000000000001';
SELECT pg_temp.ok((SELECT count(*) = 1 FROM audit.v_business_events WHERE event = 'drawer.pay_out' AND reason = 'supplies'),
  'T511 drawer operations appear as business events');

\echo 'ALL TESTS PASSED'
ROLLBACK;
