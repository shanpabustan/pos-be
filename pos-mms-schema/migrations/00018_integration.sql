-- +goose Up
-- =============================================================================
-- 00018 INTEGRATION — webhooks (subscriptions + partitioned deliveries),
-- idempotency keys, external id mapping, sync tombstones for hard-deleted
-- join rows, bulk import jobs, and the outbox claim used by the relay worker.
-- The relay (cmd/outbox-relay) runs as app_platform across tenants.
-- =============================================================================

CREATE TABLE integration.webhook_subscriptions (
  tenant_id          uuid         NOT NULL REFERENCES platform.tenants (id),
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  name               text         NOT NULL,
  url                text         NOT NULL CHECK (url ~ '^https?://'),
  event_types        text[]       NOT NULL,                      -- e.g. {sale.completed,sale.*} ; '*' = all
  secret_ciphertext  text         NOT NULL,                      -- HMAC secret, encrypted by the API (SECRET_KEY)
  org_unit_scope     uuid,                                       -- only events of locations under this node
  status             text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused','disabled')),
  failure_count      integer      NOT NULL DEFAULT 0,
  last_success_at    timestamptz,
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, org_unit_scope) REFERENCES org.org_units (tenant_id, id)
);
SELECT app.register_table('integration.webhook_subscriptions');

CREATE TABLE integration.webhook_deliveries (
  tenant_id        uuid         NOT NULL,
  created_at       timestamptz  NOT NULL DEFAULT now(),
  id               uuid         NOT NULL DEFAULT uuidv7(),
  subscription_id  uuid         NOT NULL,
  event_id         uuid         NOT NULL,
  event_type       text         NOT NULL,
  payload          jsonb        NOT NULL,
  status           text         NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','succeeded','failed','dead')),
  attempts         integer      NOT NULL DEFAULT 0,
  next_retry_at    timestamptz  NOT NULL DEFAULT now(),
  response_code    integer,
  response_body    text,                                       -- truncated
  duration_ms      integer,
  last_error       text,
  delivered_at     timestamptz,
  PRIMARY KEY (tenant_id, created_at, id),
  FOREIGN KEY (tenant_id, subscription_id) REFERENCES integration.webhook_subscriptions (tenant_id, id) ON DELETE CASCADE
) PARTITION BY RANGE (created_at);
CREATE INDEX ix_deliveries_due ON integration.webhook_deliveries (next_retry_at) WHERE status IN ('pending','failed');
CREATE INDEX ix_deliveries_sub ON integration.webhook_deliveries (tenant_id, subscription_id, created_at);
SELECT app.register_table('integration.webhook_deliveries');
SELECT app.ensure_monthly_partitions('integration.webhook_deliveries', 3, 1);

-- Idempotency-Key support for mutating API calls.
CREATE TABLE integration.idempotency_keys (
  tenant_id        uuid         NOT NULL,
  key              text         NOT NULL CHECK (length(key) BETWEEN 8 AND 200),
  request_hash     text         NOT NULL,
  method           text         NOT NULL,
  path             text         NOT NULL,
  response_status  integer,                                    -- NULL while the first request is in flight
  response_body    jsonb,
  locked_until     timestamptz  NOT NULL DEFAULT now() + interval '60 seconds',
  created_at       timestamptz  NOT NULL DEFAULT now(),
  expires_at       timestamptz  NOT NULL DEFAULT now() + interval '24 hours',
  created_by       uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, key)
);
CREATE INDEX ix_idempotency_expiry ON integration.idempotency_keys (expires_at);
SELECT app.register_table('integration.idempotency_keys');

CREATE TABLE integration.external_refs (
  tenant_id     uuid         NOT NULL,
  id            uuid         NOT NULL DEFAULT uuidv7(),
  system        citext       NOT NULL,                         -- 'shopify', 'sap', 'xero' ...
  entity_type   text         NOT NULL,                         -- 'product', 'variant', 'customer', 'sale' ...
  entity_id     uuid         NOT NULL,
  external_id   text         NOT NULL,
  metadata      jsonb        NOT NULL DEFAULT '{}',
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, system, entity_type, external_id),
  UNIQUE (tenant_id, system, entity_type, entity_id)
);
SELECT app.register_table('integration.external_refs');

-- Tombstones: terminals pull change_seq deltas; hard-deleted join rows leave
-- a tombstone with a fresh change_seq so devices can delete them too.
CREATE TABLE integration.sync_tombstones (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  table_name   text         NOT NULL,
  row_key      jsonb        NOT NULL,
  change_seq   bigint       NOT NULL DEFAULT nextval('app.change_seq'),
  deleted_at   timestamptz  NOT NULL DEFAULT now(),
  deleted_by   uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id)
);
CREATE INDEX ix_tombstones_seq ON integration.sync_tombstones (tenant_id, change_seq);
SELECT app.register_table('integration.sync_tombstones');
REVOKE UPDATE ON integration.sync_tombstones FROM app_user;

-- +goose StatementBegin
-- AFTER DELETE: record the deleted row's key columns (TG_ARGV = key columns).
CREATE FUNCTION app.tg_tombstone() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v_key jsonb := '{}'; v_row jsonb := to_jsonb(OLD); c text;
BEGIN
  FOREACH c IN ARRAY TG_ARGV LOOP
    v_key := v_key || jsonb_build_object(c, v_row -> c);
  END LOOP;
  INSERT INTO integration.sync_tombstones (tenant_id, table_name, row_key)
  VALUES (OLD.tenant_id, TG_TABLE_SCHEMA || '.' || TG_TABLE_NAME, v_key);
  RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_tombstone AFTER DELETE ON iam.role_permissions
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('role_id', 'permission_code');
CREATE TRIGGER trg_tombstone AFTER DELETE ON iam.membership_roles
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('id', 'membership_id');
CREATE TRIGGER trg_tombstone AFTER DELETE ON catalog.product_modifier_groups
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('product_id', 'modifier_group_id');
CREATE TRIGGER trg_tombstone AFTER DELETE ON catalog.variant_option_values
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('variant_id', 'attribute_id');
CREATE TRIGGER trg_tombstone AFTER DELETE ON catalog.bundle_components
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('id', 'bundle_variant_id');
CREATE TRIGGER trg_tombstone AFTER DELETE ON catalog.barcodes
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('id', 'barcode');
CREATE TRIGGER trg_tombstone AFTER DELETE ON pricing.promotion_targets
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('id', 'promotion_id');
CREATE TRIGGER trg_tombstone AFTER DELETE ON sales.location_tenders
  FOR EACH ROW EXECUTE FUNCTION app.tg_tombstone('id', 'tender_type_id');

-- ---------------------------------------------------------------- imports --
CREATE TABLE integration.import_jobs (
  tenant_id       uuid         NOT NULL,
  id              uuid         NOT NULL DEFAULT uuidv7(),
  job_type        text         NOT NULL CHECK (job_type IN ('products','prices','opening_stock','customers')),
  status          text         NOT NULL DEFAULT 'queued'
                  CHECK (status IN ('queued','running','completed','partially_completed','failed')),
  file_name       text,
  options         jsonb        NOT NULL DEFAULT '{}',
  total_rows      integer      NOT NULL DEFAULT 0,
  succeeded_rows  integer      NOT NULL DEFAULT 0,
  failed_rows     integer      NOT NULL DEFAULT 0,
  started_at      timestamptz,
  finished_at     timestamptz,
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id)
);
SELECT app.register_table('integration.import_jobs');

CREATE TABLE integration.import_job_errors (
  tenant_id   uuid         NOT NULL,
  id          uuid         NOT NULL DEFAULT uuidv7(),
  job_id      uuid         NOT NULL,
  row_no      integer      NOT NULL,
  error       text         NOT NULL,
  row_data    jsonb,
  created_at  timestamptz  NOT NULL DEFAULT now(),
  created_by  uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, job_id) REFERENCES integration.import_jobs (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX ix_import_errors_job ON integration.import_job_errors (tenant_id, job_id, row_no);
SELECT app.register_table('integration.import_job_errors');

-- ------------------------------------------------------------------ relay --
-- +goose StatementBegin
-- Fan out unpublished outbox events into webhook deliveries and mark them
-- published. SKIP LOCKED lets several relay workers run in parallel.
-- Runs as app_platform (all tenants); returns the number of events claimed.
CREATE FUNCTION integration.dispatch_outbox(p_limit integer DEFAULT 200)
RETURNS integer LANGUAGE plpgsql AS $$
DECLARE e record; v_n integer := 0;
BEGIN
  FOR e IN SELECT * FROM integration.outbox_events
            WHERE published_at IS NULL ORDER BY created_at, id
            LIMIT p_limit FOR UPDATE SKIP LOCKED
  LOOP
    INSERT INTO integration.webhook_deliveries (tenant_id, subscription_id, event_id, event_type, payload)
    SELECT e.tenant_id, s.id, e.id, e.event_type,
           jsonb_build_object('id', e.id, 'type', e.event_type, 'tenant_id', e.tenant_id,
                              'aggregate_type', e.aggregate_type, 'aggregate_id', e.aggregate_id,
                              'occurred_at', e.created_at, 'data', e.payload)
      FROM integration.webhook_subscriptions s
     WHERE s.tenant_id = e.tenant_id AND s.status = 'active'
       AND EXISTS (SELECT 1 FROM unnest(s.event_types) t
                    WHERE t = '*' OR t = e.event_type OR (right(t, 2) = '.*' AND e.event_type LIKE left(t, -1) || '%'))
       AND (s.org_unit_scope IS NULL OR NOT (e.payload ? 'location_id') OR EXISTS (
              SELECT 1 FROM org.locations l
                JOIN org.org_units lu ON lu.tenant_id = l.tenant_id AND lu.id = l.org_unit_id
                JOIN org.org_units su ON su.tenant_id = l.tenant_id AND su.id = s.org_unit_scope
               WHERE l.tenant_id = e.tenant_id AND l.id = (e.payload ->> 'location_id')::uuid AND lu.path <@ su.path));
    UPDATE integration.outbox_events SET published_at = now(), attempts = attempts + 1
     WHERE tenant_id = e.tenant_id AND created_at = e.created_at AND id = e.id;
    v_n := v_n + 1;
  END LOOP;
  RETURN v_n;
END $$;

-- Record a delivery attempt. Exponential backoff: 30s * 2^attempts, max 6h;
-- after 10 failed attempts the delivery is dead.
CREATE FUNCTION integration.record_delivery(p_tenant_id uuid, p_created_at timestamptz, p_id uuid, p_ok boolean,
                                            p_code integer, p_body text, p_duration_ms integer, p_error text)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE d integration.webhook_deliveries%ROWTYPE;
BEGIN
  UPDATE integration.webhook_deliveries
     SET attempts = attempts + 1, response_code = p_code, response_body = left(p_body, 2000),
         duration_ms = p_duration_ms, last_error = p_error,
         status = CASE WHEN p_ok THEN 'succeeded' WHEN attempts + 1 >= 10 THEN 'dead' ELSE 'failed' END,
         delivered_at = CASE WHEN p_ok THEN now() END,
         next_retry_at = CASE WHEN p_ok THEN next_retry_at
                              ELSE now() + least(interval '30 seconds' * power(2, attempts), interval '6 hours') END
   WHERE tenant_id = p_tenant_id AND created_at = p_created_at AND id = p_id
  RETURNING * INTO d;
  UPDATE integration.webhook_subscriptions
     SET failure_count = CASE WHEN p_ok THEN 0 ELSE failure_count + 1 END,
         last_success_at = CASE WHEN p_ok THEN now() ELSE last_success_at END
   WHERE tenant_id = d.tenant_id AND id = d.subscription_id;
END $$;

-- Cron: delete expired idempotency keys (run as app_platform).
CREATE FUNCTION integration.purge_idempotency_keys() RETURNS integer LANGUAGE plpgsql AS $$
DECLARE v_n integer;
BEGIN
  DELETE FROM integration.idempotency_keys WHERE expires_at < now();
  GET DIAGNOSTICS v_n = ROW_COUNT;
  RETURN v_n;
END $$;
-- +goose StatementEnd

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('integration.manage', 'retail_core', 'Manage webhooks, external ids and imports');

-- +goose Down
DELETE FROM iam.permissions WHERE code = 'integration.manage';
DROP FUNCTION IF EXISTS integration.purge_idempotency_keys();
DROP FUNCTION IF EXISTS integration.record_delivery(uuid, timestamptz, uuid, boolean, integer, text, integer, text);
DROP FUNCTION IF EXISTS integration.dispatch_outbox(integer);
DROP TRIGGER IF EXISTS trg_tombstone ON sales.location_tenders;
DROP TRIGGER IF EXISTS trg_tombstone ON pricing.promotion_targets;
DROP TRIGGER IF EXISTS trg_tombstone ON catalog.barcodes;
DROP TRIGGER IF EXISTS trg_tombstone ON catalog.bundle_components;
DROP TRIGGER IF EXISTS trg_tombstone ON catalog.variant_option_values;
DROP TRIGGER IF EXISTS trg_tombstone ON catalog.product_modifier_groups;
DROP TRIGGER IF EXISTS trg_tombstone ON iam.membership_roles;
DROP TRIGGER IF EXISTS trg_tombstone ON iam.role_permissions;
DROP FUNCTION IF EXISTS app.tg_tombstone();
DROP TABLE IF EXISTS integration.import_job_errors, integration.import_jobs, integration.sync_tombstones,
  integration.external_refs, integration.idempotency_keys, integration.webhook_deliveries,
  integration.webhook_subscriptions CASCADE;
