-- +goose Up
-- =============================================================================
-- 00009 INVENTORY DOCUMENTS
-- Adjustments, transfers (via an in-transit location per legal entity),
-- stock counts (frozen snapshot) and reservations. Every stock change goes
-- through inventory.post_movement(). Documents are editable only in 'draft';
-- afterwards only the posting functions below may touch them.
-- =============================================================================

-- +goose StatementBegin
-- Posting functions set this flag (transaction-local) so the guard trigger
-- lets them change non-draft documents.
-- A depth counter, so posting functions can call each other.
CREATE FUNCTION app.begin_posting() RETURNS void LANGUAGE sql AS $$
  SELECT set_config('app.posting', (COALESCE(NULLIF(current_setting('app.posting', true), ''), '0')::int + 1)::text, true)
$$;
CREATE FUNCTION app.end_posting() RETURNS void LANGUAGE sql AS $$
  SELECT set_config('app.posting', greatest(COALESCE(NULLIF(current_setting('app.posting', true), ''), '0')::int - 1, 0)::text, true)
$$;
CREATE FUNCTION app.is_posting() RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT COALESCE(NULLIF(current_setting('app.posting', true), ''), '0')::int > 0
$$;

-- Header guard: a document leaves 'draft' only through a posting function.
CREATE FUNCTION app.tg_guard_document() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF app.is_posting() THEN RETURN COALESCE(NEW, OLD); END IF;
  IF TG_OP = 'DELETE' THEN
    IF OLD.status <> 'draft' THEN
      RAISE EXCEPTION '%: only draft documents can be deleted', TG_TABLE_NAME;
    END IF;
    RETURN OLD;
  END IF;
  IF TG_OP = 'INSERT' AND NEW.status <> 'draft' THEN
    RAISE EXCEPTION '%: documents are created as draft', TG_TABLE_NAME;
  END IF;
  IF TG_OP = 'UPDATE' AND (OLD.status <> 'draft' OR NEW.status <> 'draft') THEN
    RAISE EXCEPTION '%: % documents are read-only (use the post/cancel functions)', TG_TABLE_NAME, OLD.status;
  END IF;
  RETURN NEW;
END $$;

-- Line guard: TG_ARGV[0] = parent table, TG_ARGV[1] = FK column to parent.
CREATE FUNCTION app.tg_guard_document_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  v_row    jsonb := to_jsonb(COALESCE(NEW, OLD));
  v_status text;
BEGIN
  IF app.is_posting() THEN RETURN COALESCE(NEW, OLD); END IF;
  EXECUTE format('SELECT status FROM %s WHERE tenant_id = $1 AND id = $2', TG_ARGV[0])
    INTO v_status USING (v_row ->> 'tenant_id')::uuid, (v_row ->> TG_ARGV[1])::uuid;
  IF v_status IS DISTINCT FROM 'draft' THEN
    RAISE EXCEPTION '%: lines of a % document cannot be changed', TG_TABLE_NAME, COALESCE(v_status, 'missing');
  END IF;
  RETURN COALESCE(NEW, OLD);
END $$;
-- +goose StatementEnd

-- ------------------------------------------------------------- adjustments --
CREATE TABLE inventory.stock_adjustments (
  tenant_id       uuid         NOT NULL,
  id              uuid         NOT NULL DEFAULT uuidv7(),
  location_id     uuid         NOT NULL,
  doc_no          text,
  business_date   date,
  reason_code_id  uuid,
  status          text         NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','posted','reversed','cancelled')),
  notes           text,
  posted_at       timestamptz,
  posted_by       uuid,
  reversed_at     timestamptz,
  reversed_by     uuid,
  reversal_reason text,
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id)    REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, reason_code_id) REFERENCES inventory.reason_codes (tenant_id, id)
);
CREATE INDEX ix_adjustments_location ON inventory.stock_adjustments (tenant_id, location_id, status);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON inventory.stock_adjustments
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document();
SELECT app.register_table('inventory.stock_adjustments');
SELECT app.enable_location_scope('inventory.stock_adjustments', 'location_id');

CREATE TABLE inventory.stock_adjustment_lines (
  tenant_id       uuid           NOT NULL,
  id              uuid           NOT NULL DEFAULT uuidv7(),
  adjustment_id   uuid           NOT NULL,
  line_no         integer        NOT NULL,
  variant_id      uuid           NOT NULL,
  lot_id          uuid,
  serial_id       uuid,
  qty             numeric(18,4)  NOT NULL CHECK (qty <> 0),     -- signed, base UoM
  unit_cost       numeric(19,4)  CHECK (unit_cost IS NULL OR unit_cost >= 0),
  reason_code_id  uuid,
  notes           text,
  created_at      timestamptz    NOT NULL DEFAULT now(),
  updated_at      timestamptz    NOT NULL DEFAULT now(),
  created_by      uuid           DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, adjustment_id, line_no),
  FOREIGN KEY (tenant_id, adjustment_id)  REFERENCES inventory.stock_adjustments (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id)     REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)         REFERENCES inventory.stock_lots (tenant_id, id),
  FOREIGN KEY (tenant_id, serial_id)      REFERENCES inventory.serial_numbers (tenant_id, id),
  FOREIGN KEY (tenant_id, reason_code_id) REFERENCES inventory.reason_codes (tenant_id, id)
);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON inventory.stock_adjustment_lines
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document_line('inventory.stock_adjustments', 'adjustment_id');
SELECT app.register_table('inventory.stock_adjustment_lines');

-- --------------------------------------------------------------- transfers --
CREATE TABLE inventory.stock_transfers (
  tenant_id            uuid         NOT NULL,
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  doc_no               text,
  source_location_id   uuid         NOT NULL,
  dest_location_id     uuid         NOT NULL,
  transit_location_id  uuid,
  is_intercompany      boolean      NOT NULL DEFAULT false,   -- set by trigger
  status               text         NOT NULL DEFAULT 'draft'
                       CHECK (status IN ('draft','shipped','partially_received','received','cancelled')),
  expected_at          timestamptz,
  shipped_at           timestamptz,
  shipped_by           uuid,
  received_at          timestamptz,
  received_by          uuid,
  notes                text,
  created_at           timestamptz  NOT NULL DEFAULT now(),
  updated_at           timestamptz  NOT NULL DEFAULT now(),
  created_by           uuid         DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, source_location_id)  REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, dest_location_id)    REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, transit_location_id) REFERENCES org.locations (tenant_id, id),
  CHECK (source_location_id <> dest_location_id)
);
CREATE INDEX ix_transfers_source ON inventory.stock_transfers (tenant_id, source_location_id, status);
CREATE INDEX ix_transfers_dest   ON inventory.stock_transfers (tenant_id, dest_location_id, status);

-- +goose StatementBegin
CREATE FUNCTION inventory.tg_transfer_intercompany() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  SELECT s.legal_entity_id <> d.legal_entity_id INTO NEW.is_intercompany
    FROM org.locations s, org.locations d
   WHERE s.tenant_id = NEW.tenant_id AND s.id = NEW.source_location_id
     AND d.tenant_id = NEW.tenant_id AND d.id = NEW.dest_location_id;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_intercompany BEFORE INSERT OR UPDATE OF source_location_id, dest_location_id
  ON inventory.stock_transfers FOR EACH ROW EXECUTE FUNCTION inventory.tg_transfer_intercompany();
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON inventory.stock_transfers
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document();
SELECT app.register_table('inventory.stock_transfers');
SELECT app.enable_location_scope('inventory.stock_transfers', 'source_location_id', 'dest_location_id');

CREATE TABLE inventory.stock_transfer_lines (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  transfer_id    uuid           NOT NULL,
  line_no        integer        NOT NULL,
  variant_id     uuid           NOT NULL,
  lot_id         uuid,
  serial_id      uuid,
  qty_requested  numeric(18,4)  NOT NULL CHECK (qty_requested > 0),
  qty_shipped    numeric(18,4)  CHECK (qty_shipped IS NULL OR qty_shipped >= 0),
  qty_received   numeric(18,4)  NOT NULL DEFAULT 0 CHECK (qty_received >= 0),
  qty_variance   numeric(18,4)  NOT NULL DEFAULT 0 CHECK (qty_variance >= 0),
  unit_cost      numeric(19,4),                             -- source cost captured at ship time
  created_at     timestamptz    NOT NULL DEFAULT now(),
  updated_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, transfer_id, line_no),
  FOREIGN KEY (tenant_id, transfer_id) REFERENCES inventory.stock_transfers (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id)  REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)      REFERENCES inventory.stock_lots (tenant_id, id),
  FOREIGN KEY (tenant_id, serial_id)   REFERENCES inventory.serial_numbers (tenant_id, id),
  CHECK (qty_received + qty_variance <= COALESCE(qty_shipped, qty_requested))
);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON inventory.stock_transfer_lines
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document_line('inventory.stock_transfers', 'transfer_id');
SELECT app.register_table('inventory.stock_transfer_lines');

-- ------------------------------------------------------------------ counts --
CREATE TABLE inventory.stock_counts (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  doc_no       text,
  location_id  uuid         NOT NULL,
  count_type   text         NOT NULL DEFAULT 'full' CHECK (count_type IN ('full','cycle','spot')),
  category_id  uuid,                                         -- optional filter for cycle counts
  status       text         NOT NULL DEFAULT 'draft'
               CHECK (status IN ('draft','counting','review','posted','cancelled')),
  snapshot_at  timestamptz,
  posted_at    timestamptz,
  posted_by    uuid,
  notes        text,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, category_id) REFERENCES catalog.categories (tenant_id, id)
);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON inventory.stock_counts
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document();
SELECT app.register_table('inventory.stock_counts');
SELECT app.enable_location_scope('inventory.stock_counts', 'location_id');

CREATE TABLE inventory.stock_count_lines (
  tenant_id    uuid           NOT NULL,
  id           uuid           NOT NULL DEFAULT uuidv7(),
  count_id     uuid           NOT NULL,
  variant_id   uuid           NOT NULL,
  lot_id       uuid,
  system_qty   numeric(18,4),                               -- frozen at snapshot
  counted_qty  numeric(18,4)  CHECK (counted_qty IS NULL OR counted_qty >= 0),
  variance     numeric(18,4),                               -- set when posted
  counted_by   uuid,
  counted_at   timestamptz,
  notes        text,
  created_at   timestamptz    NOT NULL DEFAULT now(),
  updated_at   timestamptz    NOT NULL DEFAULT now(),
  created_by   uuid           DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  CONSTRAINT uq_count_lines UNIQUE NULLS NOT DISTINCT (tenant_id, count_id, variant_id, lot_id),
  FOREIGN KEY (tenant_id, count_id)   REFERENCES inventory.stock_counts (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)     REFERENCES inventory.stock_lots (tenant_id, id)
);
SELECT app.register_table('inventory.stock_count_lines');
-- Count lines are edited while 'counting' (entering counted_qty), so they get
-- a dedicated guard instead of the draft-only one.
-- +goose StatementBegin
CREATE FUNCTION inventory.tg_guard_count_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v_status text; v_row inventory.stock_count_lines%ROWTYPE;
BEGIN
  IF app.is_posting() THEN RETURN COALESCE(NEW, OLD); END IF;
  v_row := CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
  SELECT status INTO v_status FROM inventory.stock_counts
   WHERE tenant_id = v_row.tenant_id AND id = v_row.count_id;
  IF v_status NOT IN ('draft','counting') THEN
    RAISE EXCEPTION 'stock_count_lines: count is %, lines are read-only', v_status;
  END IF;
  IF TG_OP = 'UPDATE' AND v_status = 'counting'
     AND (NEW.system_qty IS DISTINCT FROM OLD.system_qty OR NEW.variant_id <> OLD.variant_id
          OR NEW.lot_id IS DISTINCT FROM OLD.lot_id) THEN
    RAISE EXCEPTION 'stock_count_lines: only counted_qty/notes can change while counting';
  END IF;
  RETURN COALESCE(NEW, OLD);
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON inventory.stock_count_lines
  FOR EACH ROW EXECUTE FUNCTION inventory.tg_guard_count_line();

-- ------------------------------------------------------------ reservations --
CREATE TABLE inventory.stock_reservations (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  location_id      uuid           NOT NULL,
  variant_id       uuid           NOT NULL,
  qty              numeric(18,4)  NOT NULL CHECK (qty > 0),
  status           text           NOT NULL DEFAULT 'active'
                   CHECK (status IN ('active','released','consumed','expired')),
  expires_at       timestamptz,
  source_doc_type  text,                                    -- 'ecommerce_order','layaway','fnb_tab' ...
  source_doc_id    uuid,
  notes            text,
  closed_at        timestamptz,
  created_at       timestamptz    NOT NULL DEFAULT now(),
  updated_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id)  REFERENCES catalog.product_variants (tenant_id, id)
);
CREATE INDEX ix_reservations_active ON inventory.stock_reservations (tenant_id, status, expires_at) WHERE status = 'active';
CREATE INDEX ix_reservations_source ON inventory.stock_reservations (tenant_id, source_doc_type, source_doc_id);
SELECT app.register_table('inventory.stock_reservations');
SELECT app.enable_location_scope('inventory.stock_reservations', 'location_id');

-- ---------------------------------------------------------------- functions --
-- +goose StatementBegin
-- In-transit location of a legal entity; created on first use.
CREATE FUNCTION inventory.transit_location_for(p_legal_entity_id uuid, p_timezone text)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_id uuid; v_le org.legal_entities%ROWTYPE; v_unit uuid; v_code text;
BEGIN
  SELECT id INTO v_id FROM org.locations
   WHERE tenant_id = app.current_tenant_id() AND legal_entity_id = p_legal_entity_id
     AND location_type = 'virtual_transit' AND status = 'active'
   ORDER BY created_at LIMIT 1;
  IF v_id IS NOT NULL THEN RETURN v_id; END IF;

  SELECT * INTO v_le FROM org.legal_entities WHERE tenant_id = app.current_tenant_id() AND id = p_legal_entity_id;
  SELECT 'TRANSIT-' || code INTO v_code FROM org.org_units WHERE tenant_id = v_le.tenant_id AND id = v_le.org_unit_id;
  INSERT INTO org.org_units (tenant_id, parent_id, unit_type, code, name)
  VALUES (v_le.tenant_id, v_le.org_unit_id, 'location', v_code, v_le.registered_name || ' (in transit)')
  RETURNING id INTO v_unit;
  INSERT INTO org.locations (tenant_id, org_unit_id, code, name, location_type, timezone, currency_code, is_sellable)
  VALUES (v_le.tenant_id, v_unit, v_code, v_le.registered_name || ' (in transit)', 'virtual_transit',
          p_timezone, v_le.functional_currency, false)
  RETURNING id INTO v_id;
  RETURN v_id;
END $$;

-- ADJUSTMENTS --------------------------------------------------------------
CREATE FUNCTION inventory.post_adjustment(p_id uuid)
RETURNS inventory.stock_adjustments LANGUAGE plpgsql AS $$
DECLARE
  h inventory.stock_adjustments%ROWTYPE;
  l record;
BEGIN
  SELECT * INTO h FROM inventory.stock_adjustments
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock adjustment % not found', p_id; END IF;
  IF h.status <> 'draft' THEN RAISE EXCEPTION 'stock adjustment is %, not draft', h.status; END IF;
  IF NOT EXISTS (SELECT 1 FROM inventory.stock_adjustment_lines WHERE tenant_id = h.tenant_id AND adjustment_id = h.id) THEN
    RAISE EXCEPTION 'stock adjustment has no lines';
  END IF;

  PERFORM app.begin_posting();
  FOR l IN
    SELECT al.*, rc.direction
      FROM inventory.stock_adjustment_lines al
      LEFT JOIN inventory.reason_codes rc
             ON rc.tenant_id = al.tenant_id AND rc.id = COALESCE(al.reason_code_id, h.reason_code_id)
     WHERE al.tenant_id = h.tenant_id AND al.adjustment_id = h.id ORDER BY al.line_no
  LOOP
    IF (l.direction = 'in' AND l.qty < 0) OR (l.direction = 'out' AND l.qty > 0) THEN
      RAISE EXCEPTION 'line %: reason code only allows % adjustments', l.line_no, l.direction;
    END IF;
    PERFORM inventory.post_movement(
      p_location_id => h.location_id, p_variant_id => l.variant_id, p_qty => l.qty,
      p_movement_type => 'adjustment', p_unit_cost => l.unit_cost, p_lot_id => l.lot_id,
      p_serial_id => l.serial_id, p_source_doc_type => 'stock_adjustment', p_source_doc_id => h.id,
      p_source_line_id => l.id, p_reason_code_id => COALESCE(l.reason_code_id, h.reason_code_id),
      p_business_date => h.business_date);
  END LOOP;

  UPDATE inventory.stock_adjustments
     SET status = 'posted', posted_at = now(), posted_by = app.current_user_id(),
         doc_no = COALESCE(doc_no, org.issue_document_number('stock_adjustment', location_id)),
         business_date = COALESCE(business_date, org.location_business_date(location_id))
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- Reverse at the cost the original movements used.
CREATE FUNCTION inventory.reverse_adjustment(p_id uuid, p_reason text)
RETURNS inventory.stock_adjustments LANGUAGE plpgsql AS $$
DECLARE
  h inventory.stock_adjustments%ROWTYPE;
  m record;
BEGIN
  SELECT * INTO h FROM inventory.stock_adjustments
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock adjustment % not found', p_id; END IF;
  IF h.status <> 'posted' THEN RAISE EXCEPTION 'only posted adjustments can be reversed (status %)', h.status; END IF;
  IF COALESCE(trim(p_reason), '') = '' THEN RAISE EXCEPTION 'a reversal reason is required'; END IF;

  PERFORM app.begin_posting();
  FOR m IN SELECT * FROM inventory.stock_movements
            WHERE tenant_id = h.tenant_id AND source_doc_type = 'stock_adjustment' AND source_doc_id = h.id
  LOOP
    PERFORM inventory.post_movement(
      p_location_id => m.location_id, p_variant_id => m.variant_id, p_qty => -m.qty,
      p_movement_type => 'adjustment', p_unit_cost => m.unit_cost, p_lot_id => m.lot_id,
      p_serial_id => m.serial_id, p_source_doc_type => 'stock_adjustment_reversal',
      p_source_doc_id => h.id, p_source_line_id => m.source_line_id, p_reason_code_id => m.reason_code_id);
  END LOOP;
  UPDATE inventory.stock_adjustments
     SET status = 'reversed', reversed_at = now(), reversed_by = app.current_user_id(), reversal_reason = p_reason
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- TRANSFERS ----------------------------------------------------------------
-- p_lines: optional [{"line_id": "...", "qty": 5}] to ship less than requested.
CREATE FUNCTION inventory.ship_transfer(p_id uuid, p_lines jsonb DEFAULT NULL)
RETURNS inventory.stock_transfers LANGUAGE plpgsql AS $$
DECLARE
  h   inventory.stock_transfers%ROWTYPE;
  src org.locations%ROWTYPE;
  l   inventory.stock_transfer_lines%ROWTYPE;
  v_q numeric; v_transit uuid; m inventory.stock_movements%ROWTYPE; v_any boolean := false;
BEGIN
  SELECT * INTO h FROM inventory.stock_transfers
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock transfer % not found', p_id; END IF;
  IF h.status <> 'draft' THEN RAISE EXCEPTION 'stock transfer is %, not draft', h.status; END IF;

  SELECT * INTO src FROM org.locations WHERE tenant_id = h.tenant_id AND id = h.source_location_id;
  v_transit := inventory.transit_location_for(src.legal_entity_id, src.timezone);

  PERFORM app.begin_posting();
  FOR l IN SELECT * FROM inventory.stock_transfer_lines
            WHERE tenant_id = h.tenant_id AND transfer_id = h.id ORDER BY line_no
  LOOP
    v_q := COALESCE((SELECT (e ->> 'qty')::numeric FROM jsonb_array_elements(COALESCE(p_lines, '[]')) e
                      WHERE (e ->> 'line_id')::uuid = l.id), l.qty_shipped, l.qty_requested);
    IF v_q < 0 OR v_q > l.qty_requested THEN
      RAISE EXCEPTION 'line %: shipped qty % must be between 0 and requested %', l.line_no, v_q, l.qty_requested;
    END IF;
    IF v_q > 0 THEN
      m := inventory.post_movement(
        p_location_id => h.source_location_id, p_variant_id => l.variant_id, p_qty => -v_q,
        p_movement_type => 'transfer_out', p_lot_id => l.lot_id, p_serial_id => l.serial_id,
        p_source_doc_type => 'stock_transfer', p_source_doc_id => h.id, p_source_line_id => l.id);
      PERFORM inventory.post_movement(
        p_location_id => v_transit, p_variant_id => l.variant_id, p_qty => v_q,
        p_movement_type => 'transfer_in', p_unit_cost => m.unit_cost, p_lot_id => l.lot_id,
        p_serial_id => l.serial_id, p_source_doc_type => 'stock_transfer', p_source_doc_id => h.id,
        p_source_line_id => l.id);
      v_any := true;
    END IF;
    UPDATE inventory.stock_transfer_lines SET qty_shipped = v_q, unit_cost = m.unit_cost
     WHERE tenant_id = l.tenant_id AND id = l.id;
    m := NULL;
  END LOOP;
  IF NOT v_any THEN RAISE EXCEPTION 'nothing to ship'; END IF;

  UPDATE inventory.stock_transfers
     SET status = 'shipped', transit_location_id = v_transit, shipped_at = now(),
         shipped_by = app.current_user_id(),
         doc_no = COALESCE(doc_no, org.issue_document_number('stock_transfer', source_location_id))
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- p_lines: optional [{"line_id": "...", "qty": 3}]; default = all remaining.
-- p_close: write off whatever is still in transit as transfer_variance.
CREATE FUNCTION inventory.receive_transfer(p_id uuid, p_lines jsonb DEFAULT NULL, p_close boolean DEFAULT false)
RETURNS inventory.stock_transfers LANGUAGE plpgsql AS $$
DECLARE
  h inventory.stock_transfers%ROWTYPE;
  l inventory.stock_transfer_lines%ROWTYPE;
  v_q numeric; v_rem numeric; v_open boolean := false;
BEGIN
  SELECT * INTO h FROM inventory.stock_transfers
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock transfer % not found', p_id; END IF;
  IF h.status NOT IN ('shipped','partially_received') THEN
    RAISE EXCEPTION 'stock transfer is %, cannot receive', h.status;
  END IF;

  PERFORM app.begin_posting();
  FOR l IN SELECT * FROM inventory.stock_transfer_lines
            WHERE tenant_id = h.tenant_id AND transfer_id = h.id AND COALESCE(qty_shipped, 0) > 0
            ORDER BY line_no FOR UPDATE
  LOOP
    v_rem := l.qty_shipped - l.qty_received - l.qty_variance;
    IF p_lines IS NULL THEN
      v_q := v_rem;
    ELSE
      v_q := COALESCE((SELECT (e ->> 'qty')::numeric FROM jsonb_array_elements(p_lines) e
                        WHERE (e ->> 'line_id')::uuid = l.id), 0);
    END IF;
    IF v_q < 0 OR v_q > v_rem THEN
      RAISE EXCEPTION 'line %: received qty % exceeds the % still in transit', l.line_no, v_q, v_rem;
    END IF;
    IF v_q > 0 THEN
      PERFORM inventory.post_movement(
        p_location_id => h.transit_location_id, p_variant_id => l.variant_id, p_qty => -v_q,
        p_movement_type => 'transfer_out', p_unit_cost => l.unit_cost, p_lot_id => l.lot_id,
        p_serial_id => l.serial_id, p_source_doc_type => 'stock_transfer', p_source_doc_id => h.id,
        p_source_line_id => l.id);
      PERFORM inventory.post_movement(
        p_location_id => h.dest_location_id, p_variant_id => l.variant_id, p_qty => v_q,
        p_movement_type => 'transfer_in', p_unit_cost => l.unit_cost, p_lot_id => l.lot_id,
        p_serial_id => l.serial_id, p_source_doc_type => 'stock_transfer', p_source_doc_id => h.id,
        p_source_line_id => l.id);
    END IF;
    v_rem := v_rem - v_q;
    IF p_close AND v_rem > 0 THEN
      PERFORM inventory.post_movement(
        p_location_id => h.transit_location_id, p_variant_id => l.variant_id, p_qty => -v_rem,
        p_movement_type => 'transfer_variance', p_unit_cost => l.unit_cost, p_lot_id => l.lot_id,
        p_serial_id => l.serial_id, p_source_doc_type => 'stock_transfer', p_source_doc_id => h.id,
        p_source_line_id => l.id);
      UPDATE inventory.stock_transfer_lines
         SET qty_received = qty_received + v_q, qty_variance = qty_variance + v_rem
       WHERE tenant_id = l.tenant_id AND id = l.id;
    ELSE
      UPDATE inventory.stock_transfer_lines SET qty_received = qty_received + v_q
       WHERE tenant_id = l.tenant_id AND id = l.id;
      v_open := v_open OR v_rem > 0;
    END IF;
  END LOOP;

  UPDATE inventory.stock_transfers
     SET status = CASE WHEN v_open THEN 'partially_received' ELSE 'received' END,
         received_at = CASE WHEN v_open THEN received_at ELSE now() END,
         received_by = app.current_user_id()
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

CREATE FUNCTION inventory.cancel_transfer(p_id uuid)
RETURNS inventory.stock_transfers LANGUAGE plpgsql AS $$
DECLARE h inventory.stock_transfers%ROWTYPE;
BEGIN
  SELECT * INTO h FROM inventory.stock_transfers
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock transfer % not found', p_id; END IF;
  IF h.status <> 'draft' THEN RAISE EXCEPTION 'only draft transfers can be cancelled (status %)', h.status; END IF;
  PERFORM app.begin_posting();
  UPDATE inventory.stock_transfers SET status = 'cancelled'
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- COUNTS -------------------------------------------------------------------
-- Freeze system quantities. full/cycle counts get a line per balance row
-- (cycle: optionally one category subtree); spot counts keep their lines.
CREATE FUNCTION inventory.start_count(p_id uuid)
RETURNS inventory.stock_counts LANGUAGE plpgsql AS $$
DECLARE h inventory.stock_counts%ROWTYPE;
BEGIN
  SELECT * INTO h FROM inventory.stock_counts
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock count % not found', p_id; END IF;
  IF h.status <> 'draft' THEN RAISE EXCEPTION 'stock count is %, not draft', h.status; END IF;

  PERFORM app.begin_posting();
  IF h.count_type IN ('full','cycle') THEN
    INSERT INTO inventory.stock_count_lines (tenant_id, count_id, variant_id, lot_id)
    SELECT b.tenant_id, h.id, b.variant_id, b.lot_id
      FROM inventory.stock_balances b
      JOIN catalog.product_variants v ON v.tenant_id = b.tenant_id AND v.id = b.variant_id
      JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
     WHERE b.tenant_id = h.tenant_id AND b.location_id = h.location_id
       AND (b.on_hand <> 0 OR b.lot_id IS NULL)
       AND (h.category_id IS NULL OR p.category_id IN (
              SELECT c.id FROM catalog.categories c, catalog.categories root
               WHERE root.tenant_id = h.tenant_id AND root.id = h.category_id
                 AND c.tenant_id = h.tenant_id AND c.path <@ root.path))
    ON CONFLICT ON CONSTRAINT uq_count_lines DO NOTHING;
  END IF;
  UPDATE inventory.stock_count_lines cl
     SET system_qty = COALESCE((SELECT b.on_hand FROM inventory.stock_balances b
                                 WHERE b.tenant_id = cl.tenant_id AND b.location_id = h.location_id
                                   AND b.variant_id = cl.variant_id AND b.lot_id IS NOT DISTINCT FROM cl.lot_id), 0)
   WHERE cl.tenant_id = h.tenant_id AND cl.count_id = h.id;
  UPDATE inventory.stock_counts SET status = 'counting', snapshot_at = now()
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

CREATE FUNCTION inventory.submit_count(p_id uuid)
RETURNS inventory.stock_counts LANGUAGE plpgsql AS $$
DECLARE h inventory.stock_counts%ROWTYPE;
BEGIN
  SELECT * INTO h FROM inventory.stock_counts
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND OR h.status <> 'counting' THEN RAISE EXCEPTION 'stock count must be counting to submit'; END IF;
  PERFORM app.begin_posting();
  UPDATE inventory.stock_counts SET status = 'review'
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- variance = counted - system (both "as of snapshot"). Movements made after
-- the snapshot are already in on_hand and are therefore preserved: posting
-- the delta (not "set to counted") is what keeps them from distorting stock.
CREATE FUNCTION inventory.post_count(p_id uuid)
RETURNS inventory.stock_counts LANGUAGE plpgsql AS $$
DECLARE
  h inventory.stock_counts%ROWTYPE;
  l record;
  v_var numeric;
BEGIN
  SELECT * INTO h FROM inventory.stock_counts
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stock count % not found', p_id; END IF;
  IF h.status NOT IN ('counting','review') THEN RAISE EXCEPTION 'stock count is %, cannot post', h.status; END IF;

  PERFORM app.begin_posting();
  FOR l IN SELECT cl.*, p.tracking_mode
             FROM inventory.stock_count_lines cl
             JOIN catalog.product_variants v ON v.tenant_id = cl.tenant_id AND v.id = cl.variant_id
             JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
            WHERE cl.tenant_id = h.tenant_id AND cl.count_id = h.id AND cl.counted_qty IS NOT NULL
  LOOP
    v_var := l.counted_qty - COALESCE(l.system_qty, 0);
    IF v_var <> 0 THEN
      IF l.tracking_mode = 'serial' THEN
        RAISE EXCEPTION 'serial-tracked variant % has a variance; adjust it per serial', l.variant_id;
      END IF;
      PERFORM inventory.post_movement(
        p_location_id => h.location_id, p_variant_id => l.variant_id, p_qty => v_var,
        p_movement_type => 'count_variance', p_lot_id => l.lot_id,
        p_source_doc_type => 'stock_count', p_source_doc_id => h.id, p_source_line_id => l.id);
    END IF;
    UPDATE inventory.stock_count_lines SET variance = v_var WHERE tenant_id = l.tenant_id AND id = l.id;
  END LOOP;
  UPDATE inventory.stock_counts
     SET status = 'posted', posted_at = now(), posted_by = app.current_user_id(),
         doc_no = COALESCE(doc_no, org.issue_document_number('stock_count', location_id))
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

CREATE FUNCTION inventory.cancel_count(p_id uuid)
RETURNS inventory.stock_counts LANGUAGE plpgsql AS $$
DECLARE h inventory.stock_counts%ROWTYPE;
BEGIN
  SELECT * INTO h FROM inventory.stock_counts
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND OR h.status IN ('posted','cancelled') THEN RAISE EXCEPTION 'stock count cannot be cancelled'; END IF;
  PERFORM app.begin_posting();
  UPDATE inventory.stock_counts SET status = 'cancelled'
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- RESERVATIONS -------------------------------------------------------------
CREATE FUNCTION inventory.reserve_stock(p_location_id uuid, p_variant_id uuid, p_qty numeric,
                                        p_expires_at timestamptz DEFAULT NULL,
                                        p_source_doc_type text DEFAULT NULL, p_source_doc_id uuid DEFAULT NULL)
RETURNS inventory.stock_reservations LANGUAGE plpgsql AS $$
DECLARE
  v_avail numeric; r inventory.stock_reservations%ROWTYPE;
BEGIN
  IF p_qty IS NULL OR p_qty <= 0 THEN RAISE EXCEPTION 'reservation qty must be positive'; END IF;
  -- lock the variant-level row first so concurrent reservations serialise
  INSERT INTO inventory.stock_balances AS b (tenant_id, location_id, variant_id, lot_id)
  VALUES (app.current_tenant_id(), p_location_id, p_variant_id, NULL)
  ON CONFLICT ON CONSTRAINT uq_stock_balances_key DO UPDATE SET updated_at = now();

  SELECT COALESCE(sum(on_hand - reserved), 0) INTO v_avail FROM inventory.stock_balances
   WHERE tenant_id = app.current_tenant_id() AND location_id = p_location_id AND variant_id = p_variant_id;
  IF v_avail < p_qty AND NOT platform.setting_bool('inventory.allow_negative_stock', true) THEN
    RAISE EXCEPTION 'insufficient available stock to reserve: % available, % requested', v_avail, p_qty;
  END IF;

  UPDATE inventory.stock_balances SET reserved = reserved + p_qty
   WHERE tenant_id = app.current_tenant_id() AND location_id = p_location_id
     AND variant_id = p_variant_id AND lot_id IS NULL;
  INSERT INTO inventory.stock_reservations (tenant_id, location_id, variant_id, qty, expires_at, source_doc_type, source_doc_id)
  VALUES (app.current_tenant_id(), p_location_id, p_variant_id, p_qty, p_expires_at, p_source_doc_type, p_source_doc_id)
  RETURNING * INTO r;
  RETURN r;
END $$;

-- p_status: 'released' (cancelled), 'consumed' (turned into a sale), 'expired'.
CREATE FUNCTION inventory.release_reservation(p_id uuid, p_status text DEFAULT 'released')
RETURNS inventory.stock_reservations LANGUAGE plpgsql AS $$
DECLARE r inventory.stock_reservations%ROWTYPE;
BEGIN
  IF p_status NOT IN ('released','consumed','expired') THEN RAISE EXCEPTION 'invalid release status %', p_status; END IF;
  SELECT * INTO r FROM inventory.stock_reservations
   WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'reservation % not found', p_id; END IF;
  IF r.status <> 'active' THEN RAISE EXCEPTION 'reservation is already %', r.status; END IF;
  UPDATE inventory.stock_balances SET reserved = greatest(reserved - r.qty, 0)
   WHERE tenant_id = r.tenant_id AND location_id = r.location_id AND variant_id = r.variant_id AND lot_id IS NULL;
  UPDATE inventory.stock_reservations SET status = p_status, closed_at = now()
   WHERE tenant_id = r.tenant_id AND id = r.id RETURNING * INTO r;
  RETURN r;
END $$;

-- Cron: expire overdue reservations for the current tenant.
CREATE FUNCTION inventory.expire_reservations() RETURNS integer LANGUAGE plpgsql AS $$
DECLARE v_id uuid; v_n integer := 0;
BEGIN
  FOR v_id IN SELECT id FROM inventory.stock_reservations
               WHERE tenant_id = app.current_tenant_id() AND status = 'active' AND expires_at < now()
  LOOP
    PERFORM inventory.release_reservation(v_id, 'expired');
    v_n := v_n + 1;
  END LOOP;
  RETURN v_n;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS inventory.expire_reservations();
DROP FUNCTION IF EXISTS inventory.release_reservation(uuid, text);
DROP FUNCTION IF EXISTS inventory.reserve_stock(uuid, uuid, numeric, timestamptz, text, uuid);
DROP FUNCTION IF EXISTS inventory.cancel_count(uuid), inventory.post_count(uuid), inventory.submit_count(uuid), inventory.start_count(uuid);
DROP FUNCTION IF EXISTS inventory.cancel_transfer(uuid), inventory.receive_transfer(uuid, jsonb, boolean), inventory.ship_transfer(uuid, jsonb);
DROP FUNCTION IF EXISTS inventory.reverse_adjustment(uuid, text), inventory.post_adjustment(uuid);
DROP FUNCTION IF EXISTS inventory.transit_location_for(uuid, text);
DROP TABLE IF EXISTS inventory.stock_reservations, inventory.stock_count_lines, inventory.stock_counts,
  inventory.stock_transfer_lines, inventory.stock_transfers, inventory.stock_adjustment_lines,
  inventory.stock_adjustments CASCADE;
DROP FUNCTION IF EXISTS inventory.tg_guard_count_line(), inventory.tg_transfer_intercompany();
DROP FUNCTION IF EXISTS app.tg_guard_document_line(), app.tg_guard_document();
DROP FUNCTION IF EXISTS app.is_posting(), app.end_posting(), app.begin_posting();
