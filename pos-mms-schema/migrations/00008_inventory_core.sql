-- +goose Up
-- =============================================================================
-- 00008 INVENTORY CORE
-- Location-scope RLS helper, generic monthly partitioning, document-number
-- resolution, and the stock ledger: reason codes, lots, serials, movements
-- (append-only, partitioned) and balances (rebuildable projection).
-- inventory.post_movement() is the ONLY write path for stock.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS inventory;
GRANT USAGE ON SCHEMA inventory TO app_user, app_readonly, app_platform;

-- ------------------------------------------------------------------ helpers --
-- +goose StatementBegin
-- Virtual locations (in-transit, damaged, quarantine) are visible to every
-- scoped user: a store-scoped clerk must be able to ship INTO transit.
CREATE FUNCTION org.virtual_location_ids() RETURNS uuid[]
LANGUAGE sql STABLE AS $$
  SELECT COALESCE(array_agg(id), '{}') FROM org.locations
   WHERE tenant_id = app.current_tenant_id() AND location_type LIKE 'virtual\_%'
$$;

-- Restrictive org-scope policy, ANDed with tenant isolation. A row is
-- visible when ANY of the given location columns is in the caller's scope
-- (or NULL, or a virtual location). Used for USING and WITH CHECK alike.
CREATE FUNCTION app.enable_location_scope(p_tbl regclass, VARIADIC p_cols text[])
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  v_expr text;
BEGIN
  SELECT string_agg(format(
           '(%1$I IS NULL OR %1$I = ANY (app.current_location_ids()) OR %1$I IN (SELECT unnest(org.virtual_location_ids())))', c),
         ' OR ')
    INTO v_expr FROM unnest(p_cols) c;
  EXECUTE format('CREATE POLICY location_scope ON %s AS RESTRICTIVE USING (app.location_scope_is_all() OR %s)',
                 p_tbl, v_expr);
END $$;

-- Monthly range partitions on a date/timestamptz partition key, plus a
-- DEFAULT partition as a safety net. Idempotent. Run from migrations and a
-- daily cron (as the table owner): SELECT app.ensure_monthly_partitions('x.y', 3);
CREATE FUNCTION app.ensure_monthly_partitions(p_parent regclass, p_months_ahead integer DEFAULT 3,
                                              p_months_back integer DEFAULT 1)
RETURNS integer LANGUAGE plpgsql AS $$
DECLARE
  v_schema text; v_table text; v_month date; v_name text; v_created integer := 0;
  v_keytype regtype; v_suffix text;
BEGIN
  SELECT n.nspname, c.relname INTO v_schema, v_table
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.oid = p_parent;
  -- timestamptz keys get explicit UTC bounds (not the session time zone)
  SELECT a.atttypid::regtype INTO v_keytype
    FROM pg_partitioned_table pt
    JOIN pg_attribute a ON a.attrelid = pt.partrelid AND a.attnum = pt.partattrs[0]
   WHERE pt.partrelid = p_parent;
  v_suffix := CASE WHEN v_keytype = 'timestamp with time zone'::regtype THEN ' 00:00:00+00' ELSE '' END;
  FOR i IN -p_months_back .. p_months_ahead LOOP
    v_month := (date_trunc('month', current_date) + make_interval(months => i))::date;
    v_name  := format('%s_p%s', v_table, to_char(v_month, 'YYYYMM'));
    IF to_regclass(format('%I.%I', v_schema, v_name)) IS NULL THEN
      EXECUTE format('CREATE TABLE %I.%I PARTITION OF %s FOR VALUES FROM (%L) TO (%L)',
                     v_schema, v_name, p_parent, v_month::text || v_suffix,
                     (v_month + interval '1 month')::date::text || v_suffix);
      v_created := v_created + 1;
    END IF;
  END LOOP;
  IF to_regclass(format('%I.%I', v_schema, v_table || '_default')) IS NULL THEN
    EXECUTE format('CREATE TABLE %I.%I PARTITION OF %s DEFAULT', v_schema, v_table || '_default', p_parent);
  END IF;
  RETURN v_created;
END $$;

-- Most specific active numbering sequence for a document at a location:
-- location -> legal entity -> tenant. NULL when none is configured.
CREATE FUNCTION org.issue_document_number(p_doc_type text, p_location_id uuid)
RETURNS text LANGUAGE plpgsql AS $$
DECLARE
  v_seq uuid;
BEGIN
  SELECT s.id INTO v_seq
    FROM org.document_sequences s
    LEFT JOIN org.locations l ON l.tenant_id = s.tenant_id AND l.id = p_location_id
   WHERE s.tenant_id = app.current_tenant_id() AND s.doc_type = p_doc_type
     AND ((s.scope_type = 'location' AND s.scope_id = p_location_id)
       OR (s.scope_type = 'legal_entity' AND s.scope_id = l.legal_entity_id)
       OR  s.scope_type = 'tenant')
   ORDER BY CASE s.scope_type WHEN 'location' THEN 1 WHEN 'legal_entity' THEN 2 ELSE 3 END
   LIMIT 1;
  IF v_seq IS NULL THEN RETURN NULL; END IF;
  RETURN org.next_document_number(v_seq);
END $$;

-- Typed tenant setting with a default.
CREATE FUNCTION platform.setting_bool(p_key text, p_default boolean)
RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT COALESCE((SELECT (value #>> '{}')::boolean FROM platform.tenant_settings
                    WHERE tenant_id = app.current_tenant_id() AND key = p_key), p_default)
$$;

-- Business date "today" at a location (its IANA time zone).
CREATE FUNCTION org.location_business_date(p_location_id uuid, p_at timestamptz DEFAULT now())
RETURNS date LANGUAGE sql STABLE AS $$
  SELECT (p_at AT TIME ZONE timezone)::date FROM org.locations
   WHERE tenant_id = app.current_tenant_id() AND id = p_location_id
$$;
-- +goose StatementEnd

-- ------------------------------------------------------------- reason codes --
CREATE TABLE inventory.reason_codes (
  tenant_id       uuid         NOT NULL REFERENCES platform.tenants (id),
  id              uuid         NOT NULL DEFAULT uuidv7(),
  code            citext       NOT NULL,
  name            text         NOT NULL,
  direction       text         NOT NULL CHECK (direction IN ('in','out','both')),
  gl_account_hint text,
  status          text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  change_seq      bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
COMMENT ON TABLE inventory.reason_codes IS 'Why stock was adjusted (damage, theft, expiry, sampling, found ...).';
SELECT app.register_table('inventory.reason_codes');

-- --------------------------------------------------------------------- lots --
CREATE TABLE inventory.stock_lots (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  variant_id       uuid           NOT NULL,
  lot_no           citext         NOT NULL,
  expiry_date      date,
  manufactured_on  date,
  supplier_id      uuid,                                    -- FK added in Phase 4 (purchasing.suppliers)
  unit_cost        numeric(19,4),
  currency_code    char(3)        REFERENCES ref.currencies (code),
  status           text           NOT NULL DEFAULT 'active'
                   CHECK (status IN ('active','quarantine','expired','recalled')),
  attributes       jsonb          NOT NULL DEFAULT '{}',
  created_at       timestamptz    NOT NULL DEFAULT now(),
  updated_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer        NOT NULL DEFAULT 1,
  change_seq       bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, variant_id, lot_no),
  FOREIGN KEY (tenant_id, variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  CHECK (unit_cost IS NULL OR unit_cost >= 0)
);
CREATE INDEX ix_stock_lots_expiry ON inventory.stock_lots (tenant_id, variant_id, expiry_date);
SELECT app.register_table('inventory.stock_lots');

-- ------------------------------------------------------------------ serials --
CREATE TABLE inventory.serial_numbers (
  tenant_id            uuid         NOT NULL,
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  variant_id           uuid         NOT NULL,
  serial_no            citext       NOT NULL,
  lot_id               uuid,
  status               text         NOT NULL DEFAULT 'registered'
                       CHECK (status IN ('registered','in_stock','reserved','sold','returned','scrapped','in_transit')),
  current_location_id  uuid,
  last_movement_id     uuid,                                -- no FK: movements are partitioned
  created_at           timestamptz  NOT NULL DEFAULT now(),
  updated_at           timestamptz  NOT NULL DEFAULT now(),
  created_by           uuid         DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer      NOT NULL DEFAULT 1,
  change_seq           bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, variant_id, serial_no),
  FOREIGN KEY (tenant_id, variant_id)          REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)              REFERENCES inventory.stock_lots (tenant_id, id),
  FOREIGN KEY (tenant_id, current_location_id) REFERENCES org.locations (tenant_id, id)
);
CREATE INDEX ix_serials_location ON inventory.serial_numbers (tenant_id, current_location_id, status);
SELECT app.register_table('inventory.serial_numbers');
SELECT app.enable_location_scope('inventory.serial_numbers', 'current_location_id');

-- ---------------------------------------------------------------- movements --
CREATE TABLE inventory.stock_movements (
  tenant_id        uuid           NOT NULL,
  business_date    date           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  location_id      uuid           NOT NULL,
  variant_id       uuid           NOT NULL,
  lot_id           uuid,
  serial_id        uuid,
  qty              numeric(18,4)  NOT NULL CHECK (qty <> 0),   -- signed, base UoM
  uom_id           uuid,                                       -- UoM the user entered (snapshot)
  qty_in_uom       numeric(18,4),
  unit_cost        numeric(19,4)  NOT NULL DEFAULT 0,
  total_cost       numeric(19,4)  NOT NULL DEFAULT 0,
  currency_code    char(3)        NOT NULL REFERENCES ref.currencies (code),
  movement_type    text           NOT NULL CHECK (movement_type IN (
                     'opening_balance','receipt','supplier_return','sale','sale_return','sale_void',
                     'transfer_out','transfer_in','transfer_variance','adjustment','count_variance',
                     'production_in','production_out','recipe_consumption')),
  source_doc_type  text,
  source_doc_id    uuid,
  source_line_id   uuid,
  reason_code_id   uuid,
  occurred_at      timestamptz    NOT NULL DEFAULT now(),
  created_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, business_date, id),
  FOREIGN KEY (tenant_id, location_id)    REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id)     REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)         REFERENCES inventory.stock_lots (tenant_id, id),
  FOREIGN KEY (tenant_id, serial_id)      REFERENCES inventory.serial_numbers (tenant_id, id),
  FOREIGN KEY (tenant_id, reason_code_id) REFERENCES inventory.reason_codes (tenant_id, id)
) PARTITION BY RANGE (business_date);
COMMENT ON TABLE inventory.stock_movements IS
  'Append-only stock ledger. Written only by inventory.post_movement(); app_user has no UPDATE/DELETE.';
CREATE INDEX ix_movements_key    ON inventory.stock_movements (tenant_id, location_id, variant_id, business_date);
CREATE INDEX ix_movements_source ON inventory.stock_movements (tenant_id, source_doc_type, source_doc_id);
CREATE INDEX ix_movements_lot    ON inventory.stock_movements (tenant_id, lot_id) WHERE lot_id IS NOT NULL;
SELECT app.register_table('inventory.stock_movements');
REVOKE UPDATE, DELETE ON inventory.stock_movements FROM app_user, app_platform;
SELECT app.enable_location_scope('inventory.stock_movements', 'location_id');
SELECT app.ensure_monthly_partitions('inventory.stock_movements', 3, 1);

-- ----------------------------------------------------------------- balances --
CREATE TABLE inventory.stock_balances (
  tenant_id         uuid           NOT NULL,
  id                uuid           NOT NULL DEFAULT uuidv7(),
  location_id       uuid           NOT NULL,
  variant_id        uuid           NOT NULL,
  lot_id            uuid,
  on_hand           numeric(18,4)  NOT NULL DEFAULT 0,
  reserved          numeric(18,4)  NOT NULL DEFAULT 0 CHECK (reserved >= 0),
  available         numeric(18,4)  GENERATED ALWAYS AS (on_hand - reserved) STORED,
  on_order          numeric(18,4)  NOT NULL DEFAULT 0 CHECK (on_order >= 0),
  avg_cost          numeric(19,4)  NOT NULL DEFAULT 0,
  last_movement_at  timestamptz,
  updated_at        timestamptz    NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  CONSTRAINT uq_stock_balances_key UNIQUE NULLS NOT DISTINCT (tenant_id, location_id, variant_id, lot_id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id)  REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)      REFERENCES inventory.stock_lots (tenant_id, id)
);
COMMENT ON TABLE inventory.stock_balances IS
  'Projection of stock_movements per location x variant x lot (rebuild with inventory.rebuild_balances()).';
CREATE INDEX ix_balances_variant ON inventory.stock_balances (tenant_id, variant_id);
SELECT app.register_table('inventory.stock_balances');
SELECT app.enable_location_scope('inventory.stock_balances', 'location_id');

-- ------------------------------------------------------------ post_movement --
-- +goose StatementBegin
-- Direction each movement type must have (+1 in, -1 out, 0 either).
CREATE FUNCTION inventory.movement_sign(p_type text) RETURNS integer
LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE
    WHEN p_type IN ('opening_balance','receipt','sale_return','sale_void','transfer_in','production_in') THEN 1
    WHEN p_type IN ('sale','supplier_return','transfer_out','transfer_variance','production_out','recipe_consumption') THEN -1
    ELSE 0 END
$$;

-- The single write path for stock. Callers use named arguments:
--   SELECT * FROM inventory.post_movement(p_location_id => .., p_variant_id => ..,
--            p_qty => -2, p_movement_type => 'sale', p_source_doc_type => 'sale', ...)
-- In one statement it inserts the movement, upserts the balance (row-locked,
-- so concurrent posts never lose updates), keeps moving-average cost, applies
-- the negative-stock rule and keeps serial status in step.
CREATE FUNCTION inventory.post_movement(
  p_location_id     uuid,
  p_variant_id      uuid,
  p_qty             numeric,
  p_movement_type   text,
  p_unit_cost       numeric     DEFAULT NULL,   -- inbound cost; NULL => current average (or lot cost)
  p_lot_id          uuid        DEFAULT NULL,
  p_serial_id       uuid        DEFAULT NULL,
  p_source_doc_type text        DEFAULT NULL,
  p_source_doc_id   uuid        DEFAULT NULL,
  p_source_line_id  uuid        DEFAULT NULL,
  p_reason_code_id  uuid        DEFAULT NULL,
  p_uom_id          uuid        DEFAULT NULL,
  p_qty_in_uom      numeric     DEFAULT NULL,
  p_business_date   date        DEFAULT NULL,
  p_occurred_at     timestamptz DEFAULT now())
RETURNS inventory.stock_movements LANGUAGE plpgsql AS $$
DECLARE
  v_tenant   uuid := app.current_tenant_id();
  v_loc      org.locations%ROWTYPE;
  v_mode     text;
  v_tracking text;
  v_sign     integer := inventory.movement_sign(p_movement_type);
  v_bal      inventory.stock_balances%ROWTYPE;
  v_cost     numeric;
  v_serial   inventory.serial_numbers%ROWTYPE;
  v_lot      inventory.stock_lots%ROWTYPE;
  m          inventory.stock_movements%ROWTYPE;
BEGIN
  IF v_tenant IS NULL THEN RAISE EXCEPTION 'post_movement: no tenant context'; END IF;
  IF p_qty IS NULL OR p_qty = 0 THEN RAISE EXCEPTION 'post_movement: qty must be non-zero'; END IF;
  IF v_sign <> 0 AND sign(p_qty) <> v_sign THEN
    RAISE EXCEPTION 'post_movement: % must be %', p_movement_type, CASE v_sign WHEN 1 THEN 'positive' ELSE 'negative' END;
  END IF;

  SELECT * INTO v_loc FROM org.locations WHERE tenant_id = v_tenant AND id = p_location_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'post_movement: location % not found', p_location_id; END IF;
  IF NOT v_loc.is_stock_holding THEN
    RAISE EXCEPTION 'post_movement: location % does not hold stock', v_loc.code;
  END IF;

  SELECT p.inventory_mode, p.tracking_mode INTO v_mode, v_tracking
    FROM catalog.product_variants v
    JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
   WHERE v.tenant_id = v_tenant AND v.id = p_variant_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'post_movement: variant % not found', p_variant_id; END IF;
  IF v_mode <> 'stocked' THEN
    RAISE EXCEPTION 'post_movement: variant % is not stocked (inventory_mode=%); post its components', p_variant_id, v_mode;
  END IF;

  -- lot / serial rules
  IF v_tracking = 'lot' AND p_lot_id IS NULL THEN
    RAISE EXCEPTION 'post_movement: lot-tracked variant requires a lot (use inventory.post_movement_fefo for outbound)';
  END IF;
  IF p_lot_id IS NOT NULL THEN
    SELECT * INTO v_lot FROM inventory.stock_lots WHERE tenant_id = v_tenant AND id = p_lot_id;
    IF NOT FOUND OR v_lot.variant_id <> p_variant_id THEN
      RAISE EXCEPTION 'post_movement: lot % does not belong to variant %', p_lot_id, p_variant_id;
    END IF;
  END IF;
  IF v_tracking = 'serial' THEN
    IF p_serial_id IS NULL THEN RAISE EXCEPTION 'post_movement: serial-tracked variant requires a serial'; END IF;
    IF abs(p_qty) <> 1 THEN RAISE EXCEPTION 'post_movement: serial movements must be +1 or -1'; END IF;
    SELECT * INTO v_serial FROM inventory.serial_numbers
     WHERE tenant_id = v_tenant AND id = p_serial_id FOR UPDATE;
    IF NOT FOUND OR v_serial.variant_id <> p_variant_id THEN
      RAISE EXCEPTION 'post_movement: serial % does not belong to variant %', p_serial_id, p_variant_id;
    END IF;
    IF p_qty < 0 AND NOT (v_serial.status IN ('in_stock','reserved') AND v_serial.current_location_id = p_location_id) THEN
      RAISE EXCEPTION 'post_movement: serial % is not in stock at % (status %)', v_serial.serial_no, v_loc.code, v_serial.status;
    END IF;
    IF p_qty > 0 AND v_serial.status = 'in_stock' THEN
      RAISE EXCEPTION 'post_movement: serial % is already in stock', v_serial.serial_no;
    END IF;
  ELSIF p_serial_id IS NOT NULL THEN
    RAISE EXCEPTION 'post_movement: variant % is not serial-tracked', p_variant_id;
  END IF;

  -- cost: inbound uses the given cost; otherwise the lot cost / current average
  SELECT * INTO v_bal FROM inventory.stock_balances
   WHERE tenant_id = v_tenant AND location_id = p_location_id AND variant_id = p_variant_id
     AND lot_id IS NOT DISTINCT FROM p_lot_id;
  v_cost := COALESCE(CASE WHEN p_qty > 0 THEN p_unit_cost END,
                     v_lot.unit_cost, v_bal.avg_cost, p_unit_cost, 0);

  INSERT INTO inventory.stock_balances AS b
         (tenant_id, location_id, variant_id, lot_id, on_hand, avg_cost, last_movement_at)
  VALUES (v_tenant, p_location_id, p_variant_id, p_lot_id, p_qty, v_cost, p_occurred_at)
  ON CONFLICT ON CONSTRAINT uq_stock_balances_key DO UPDATE
     SET on_hand  = b.on_hand + EXCLUDED.on_hand,
         avg_cost = CASE
                      WHEN EXCLUDED.on_hand > 0 AND b.on_hand <= 0 THEN EXCLUDED.avg_cost
                      WHEN EXCLUDED.on_hand > 0 THEN
                        round((b.on_hand * b.avg_cost + EXCLUDED.on_hand * EXCLUDED.avg_cost)
                              / (b.on_hand + EXCLUDED.on_hand), 4)
                      ELSE b.avg_cost END,
         last_movement_at = greatest(b.last_movement_at, EXCLUDED.last_movement_at),
         updated_at = now()
  RETURNING b.* INTO v_bal;

  IF v_bal.on_hand < 0 AND (v_tracking <> 'none' OR NOT platform.setting_bool('inventory.allow_negative_stock', true)) THEN
    RAISE EXCEPTION 'insufficient stock: variant % at % would be % (negative stock not allowed)',
      p_variant_id, v_loc.code, v_bal.on_hand;
  END IF;

  INSERT INTO inventory.stock_movements (
    tenant_id, business_date, location_id, variant_id, lot_id, serial_id, qty, uom_id, qty_in_uom,
    unit_cost, total_cost, currency_code, movement_type, source_doc_type, source_doc_id, source_line_id,
    reason_code_id, occurred_at)
  VALUES (
    v_tenant, COALESCE(p_business_date, (p_occurred_at AT TIME ZONE v_loc.timezone)::date),
    p_location_id, p_variant_id, p_lot_id, p_serial_id, p_qty, p_uom_id, p_qty_in_uom,
    v_cost, round(p_qty * v_cost, 4), v_loc.currency_code, p_movement_type, p_source_doc_type,
    p_source_doc_id, p_source_line_id, p_reason_code_id, p_occurred_at)
  RETURNING * INTO m;

  IF p_serial_id IS NOT NULL THEN
    UPDATE inventory.serial_numbers
       SET status = CASE
                      WHEN p_qty > 0 THEN 'in_stock'
                      WHEN p_movement_type = 'sale' THEN 'sold'
                      WHEN p_movement_type = 'transfer_out' THEN 'in_transit'
                      WHEN p_movement_type = 'supplier_return' THEN 'returned'
                      ELSE 'scrapped' END,
           current_location_id = CASE WHEN p_qty > 0 THEN p_location_id ELSE NULL END,
           last_movement_id = m.id
     WHERE tenant_id = v_tenant AND id = p_serial_id;
  END IF;
  RETURN m;
END $$;

-- Recompute balances from the ledger (repair / audit). Keeps reserved and
-- on_order (they are not ledger-derived) and recomputes on_hand.
CREATE FUNCTION inventory.rebuild_balances(p_location_id uuid DEFAULT NULL)
RETURNS integer LANGUAGE plpgsql AS $$
DECLARE v_n integer;
BEGIN
  WITH agg AS (
    SELECT location_id, variant_id, lot_id, sum(qty) AS on_hand, max(occurred_at) AS last_at
      FROM inventory.stock_movements
     WHERE tenant_id = app.current_tenant_id()
       AND (p_location_id IS NULL OR location_id = p_location_id)
     GROUP BY location_id, variant_id, lot_id)
  INSERT INTO inventory.stock_balances AS b (tenant_id, location_id, variant_id, lot_id, on_hand, last_movement_at)
  SELECT app.current_tenant_id(), location_id, variant_id, lot_id, on_hand, last_at FROM agg
  ON CONFLICT ON CONSTRAINT uq_stock_balances_key DO UPDATE
     SET on_hand = EXCLUDED.on_hand, last_movement_at = EXCLUDED.last_movement_at, updated_at = now();
  GET DIAGNOSTICS v_n = ROW_COUNT;
  RETURN v_n;
END $$;

CREATE FUNCTION inventory.ensure_partitions(p_months_ahead integer DEFAULT 3)
RETURNS integer LANGUAGE sql AS $$
  SELECT app.ensure_monthly_partitions('inventory.stock_movements', p_months_ahead, 1)
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS inventory.ensure_partitions(integer);
DROP FUNCTION IF EXISTS inventory.rebuild_balances(uuid);
DROP FUNCTION IF EXISTS inventory.post_movement(uuid, uuid, numeric, text, numeric, uuid, uuid, text, uuid, uuid, uuid, uuid, numeric, date, timestamptz);
DROP FUNCTION IF EXISTS inventory.movement_sign(text);
DROP TABLE IF EXISTS inventory.stock_balances, inventory.stock_movements, inventory.serial_numbers,
  inventory.stock_lots, inventory.reason_codes CASCADE;
DROP SCHEMA IF EXISTS inventory CASCADE;
DROP FUNCTION IF EXISTS org.location_business_date(uuid, timestamptz);
DROP FUNCTION IF EXISTS platform.setting_bool(text, boolean);
DROP FUNCTION IF EXISTS org.issue_document_number(text, uuid);
DROP FUNCTION IF EXISTS app.ensure_monthly_partitions(regclass, integer, integer);
DROP FUNCTION IF EXISTS app.enable_location_scope(regclass, text[]);
DROP FUNCTION IF EXISTS org.virtual_location_ids();
