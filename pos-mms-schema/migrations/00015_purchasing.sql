-- +goose Up
-- =============================================================================
-- 00015 PURCHASING — suppliers, supplier items (dated costs), purchase orders,
-- goods receipts (lots/serials, landed cost), supplier returns, suggested
-- orders from replenishment rules. Stock moves only via post_movement.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS purchasing;
GRANT USAGE ON SCHEMA purchasing TO app_user, app_readonly, app_platform;

CREATE TABLE purchasing.suppliers (
  tenant_id           uuid         NOT NULL REFERENCES platform.tenants (id),
  id                  uuid         NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id   uuid         NOT NULL,
  code                citext       NOT NULL,
  name                text         NOT NULL,
  legal_name          text,
  tax_id              text,
  currency_code       char(3)      NOT NULL REFERENCES ref.currencies (code),
  payment_terms_days  integer      NOT NULL DEFAULT 30 CHECK (payment_terms_days >= 0),
  lead_time_days      integer      NOT NULL DEFAULT 7 CHECK (lead_time_days >= 0),
  email               citext,
  phone               text,
  address             jsonb        NOT NULL DEFAULT '{}',
  status              text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','on_hold','archived')),
  created_at          timestamptz  NOT NULL DEFAULT now(),
  updated_at          timestamptz  NOT NULL DEFAULT now(),
  created_by          uuid         DEFAULT app.current_user_id(),
  updated_by          uuid,
  version             integer      NOT NULL DEFAULT 1,
  change_seq          bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id)
);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON purchasing.suppliers
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('purchasing.supplier', 'create');
SELECT app.register_table('purchasing.suppliers');

CREATE TABLE purchasing.supplier_contacts (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  supplier_id  uuid         NOT NULL,
  name         text         NOT NULL,
  role         text,
  email        citext,
  phone        text,
  is_primary   boolean      NOT NULL DEFAULT false,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, supplier_id) REFERENCES purchasing.suppliers (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('purchasing.supplier_contacts');

CREATE TABLE purchasing.supplier_items (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  supplier_id      uuid           NOT NULL,
  variant_id       uuid           NOT NULL,
  supplier_sku     text,
  purchase_uom_id  uuid           NOT NULL,
  cost             numeric(19,4)  NOT NULL CHECK (cost >= 0),       -- per purchase UoM, supplier currency
  currency_code    char(3)        NOT NULL REFERENCES ref.currencies (code),
  lead_time_days   integer        CHECK (lead_time_days IS NULL OR lead_time_days >= 0),
  moq              numeric(18,4)  NOT NULL DEFAULT 1 CHECK (moq > 0),  -- in purchase UoM
  pack_multiple    numeric(18,4)  NOT NULL DEFAULT 1 CHECK (pack_multiple > 0),
  is_preferred     boolean        NOT NULL DEFAULT false,
  valid_from       timestamptz    NOT NULL DEFAULT now(),
  valid_to         timestamptz,
  created_at       timestamptz    NOT NULL DEFAULT now(),
  updated_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer        NOT NULL DEFAULT 1,
  change_seq       bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, supplier_id)     REFERENCES purchasing.suppliers (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id)      REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, purchase_uom_id) REFERENCES catalog.uoms (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_to > valid_from),
  EXCLUDE USING gist (tenant_id WITH =, supplier_id WITH =, variant_id WITH =, purchase_uom_id WITH =,
                      tstzrange(valid_from, valid_to, '[)') WITH &&)
);
CREATE INDEX ix_supplier_items_variant ON purchasing.supplier_items (tenant_id, variant_id);
SELECT app.register_table('purchasing.supplier_items');

-- ----------------------------------------------------------- purchase orders --
CREATE TABLE purchasing.purchase_orders (
  tenant_id            uuid           NOT NULL,
  id                   uuid           NOT NULL DEFAULT uuidv7(),
  doc_no               text,
  legal_entity_id      uuid,                                     -- derived from ship-to (trigger)
  ship_to_location_id  uuid           NOT NULL,
  supplier_id          uuid           NOT NULL,
  currency_code        char(3)        NOT NULL REFERENCES ref.currencies (code),
  fx_rate              numeric(19,8)  NOT NULL DEFAULT 1,       -- PO currency -> ship-to location currency
  status               text           NOT NULL DEFAULT 'draft' CHECK (status IN
                         ('draft','submitted','approved','sent','partially_received','received','closed','cancelled')),
  expected_at          timestamptz,
  submitted_at         timestamptz,
  approved_by          uuid,
  approved_at          timestamptz,
  sent_at              timestamptz,
  closed_at            timestamptz,
  subtotal             numeric(19,4)  NOT NULL DEFAULT 0,
  notes                text,
  source               text           NOT NULL DEFAULT 'manual' CHECK (source IN ('manual','suggested','intercompany')),
  created_at           timestamptz    NOT NULL DEFAULT now(),
  updated_at           timestamptz    NOT NULL DEFAULT now(),
  created_by           uuid           DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, ship_to_location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, supplier_id)         REFERENCES purchasing.suppliers (tenant_id, id),
  FOREIGN KEY (tenant_id, legal_entity_id)     REFERENCES org.legal_entities (tenant_id, id)
);
CREATE INDEX ix_po_supplier ON purchasing.purchase_orders (tenant_id, supplier_id, status);
CREATE INDEX ix_po_location ON purchasing.purchase_orders (tenant_id, ship_to_location_id, status);
-- +goose StatementBegin
CREATE FUNCTION purchasing.tg_po_legal_entity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  SELECT legal_entity_id INTO NEW.legal_entity_id FROM org.locations
   WHERE tenant_id = NEW.tenant_id AND id = NEW.ship_to_location_id;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_legal_entity BEFORE INSERT OR UPDATE OF ship_to_location_id ON purchasing.purchase_orders
  FOR EACH ROW EXECUTE FUNCTION purchasing.tg_po_legal_entity();
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON purchasing.purchase_orders
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document();
SELECT app.register_table('purchasing.purchase_orders');
SELECT app.enable_location_scope('purchasing.purchase_orders', 'ship_to_location_id');

CREATE TABLE purchasing.purchase_order_lines (
  tenant_id         uuid           NOT NULL,
  id                uuid           NOT NULL DEFAULT uuidv7(),
  po_id             uuid           NOT NULL,
  line_no           integer        NOT NULL,
  variant_id        uuid           NOT NULL,
  uom_id            uuid           NOT NULL,                     -- purchase UoM
  factor_to_base    numeric(18,6)  NOT NULL DEFAULT 1,           -- set by trigger
  qty_ordered       numeric(18,4)  NOT NULL CHECK (qty_ordered > 0),
  qty_received      numeric(18,4)  NOT NULL DEFAULT 0 CHECK (qty_received >= 0),
  qty_cancelled     numeric(18,4)  NOT NULL DEFAULT 0 CHECK (qty_cancelled >= 0),
  unit_cost         numeric(19,4)  NOT NULL CHECK (unit_cost >= 0),  -- per purchase UoM, PO currency
  line_total        numeric(19,4)  GENERATED ALWAYS AS (round(qty_ordered * unit_cost, 4)) STORED,
  supplier_sku      text,
  created_at        timestamptz    NOT NULL DEFAULT now(),
  updated_at        timestamptz    NOT NULL DEFAULT now(),
  created_by        uuid           DEFAULT app.current_user_id(),
  updated_by        uuid,
  version           integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, po_id, line_no),
  FOREIGN KEY (tenant_id, po_id)      REFERENCES purchasing.purchase_orders (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, uom_id)     REFERENCES catalog.uoms (tenant_id, id),
  CHECK (qty_received + qty_cancelled <= qty_ordered * 1.1)    -- 10% over-receipt tolerance
);
-- +goose StatementBegin
CREATE FUNCTION purchasing.tg_po_line_factor() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE v_prod uuid; v_base uuid;
BEGIN
  SELECT p.id, p.base_uom_id INTO v_prod, v_base FROM catalog.product_variants v
    JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
   WHERE v.tenant_id = NEW.tenant_id AND v.id = NEW.variant_id;
  NEW.factor_to_base := catalog.convert_qty(v_prod, 1, NEW.uom_id, v_base);
  IF NEW.factor_to_base IS NULL THEN
    RAISE EXCEPTION 'unit % cannot be converted to the base unit of the item', NEW.uom_id;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_factor BEFORE INSERT OR UPDATE OF uom_id, variant_id ON purchasing.purchase_order_lines
  FOR EACH ROW EXECUTE FUNCTION purchasing.tg_po_line_factor();
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON purchasing.purchase_order_lines
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document_line('purchasing.purchase_orders', 'po_id');
SELECT app.register_table('purchasing.purchase_order_lines');

-- ------------------------------------------------------------ goods receipts --
CREATE TABLE purchasing.goods_receipts (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  doc_no         text,
  po_id          uuid,                                          -- NULL = standalone receipt
  location_id    uuid           NOT NULL,
  supplier_id    uuid           NOT NULL,
  currency_code  char(3)        NOT NULL REFERENCES ref.currencies (code),
  fx_rate        numeric(19,8)  NOT NULL DEFAULT 1,             -- receipt currency -> location currency
  supplier_ref   text,                                          -- delivery note / invoice no
  status         text           NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','posted','cancelled')),
  received_at    timestamptz,
  posted_by      uuid,
  notes          text,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  updated_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, po_id)       REFERENCES purchasing.purchase_orders (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, supplier_id) REFERENCES purchasing.suppliers (tenant_id, id)
);
CREATE INDEX ix_grn_po ON purchasing.goods_receipts (tenant_id, po_id);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON purchasing.goods_receipts
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document();
SELECT app.register_table('purchasing.goods_receipts');
SELECT app.enable_location_scope('purchasing.goods_receipts', 'location_id');

CREATE TABLE purchasing.goods_receipt_lines (
  tenant_id         uuid           NOT NULL,
  id                uuid           NOT NULL DEFAULT uuidv7(),
  receipt_id        uuid           NOT NULL,
  line_no           integer        NOT NULL,
  po_line_id        uuid,
  variant_id        uuid           NOT NULL,
  uom_id            uuid           NOT NULL,
  qty               numeric(18,4)  NOT NULL CHECK (qty > 0),     -- in uom
  unit_cost         numeric(19,4)  NOT NULL CHECK (unit_cost >= 0),  -- per uom, receipt currency
  landed_cost       numeric(19,4)  NOT NULL DEFAULT 0 CHECK (landed_cost >= 0),  -- extra per uom (freight, duty)
  lot_no            text,
  expiry_date       date,
  manufactured_on   date,
  serial_nos        text[],
  lot_id            uuid,                                          -- set when posted
  created_at        timestamptz    NOT NULL DEFAULT now(),
  updated_at        timestamptz    NOT NULL DEFAULT now(),
  created_by        uuid           DEFAULT app.current_user_id(),
  updated_by        uuid,
  version           integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, receipt_id, line_no),
  FOREIGN KEY (tenant_id, receipt_id) REFERENCES purchasing.goods_receipts (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, po_line_id) REFERENCES purchasing.purchase_order_lines (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, uom_id)     REFERENCES catalog.uoms (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)     REFERENCES inventory.stock_lots (tenant_id, id)
);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON purchasing.goods_receipt_lines
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document_line('purchasing.goods_receipts', 'receipt_id');
SELECT app.register_table('purchasing.goods_receipt_lines');

-- ----------------------------------------------------------- supplier returns --
CREATE TABLE purchasing.supplier_returns (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  doc_no       text,
  supplier_id  uuid         NOT NULL,
  location_id  uuid         NOT NULL,
  receipt_id   uuid,
  reason       text,
  status       text         NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','posted','cancelled')),
  posted_at    timestamptz,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, supplier_id) REFERENCES purchasing.suppliers (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, receipt_id)  REFERENCES purchasing.goods_receipts (tenant_id, id)
);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON purchasing.supplier_returns
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document();
SELECT app.register_table('purchasing.supplier_returns');
SELECT app.enable_location_scope('purchasing.supplier_returns', 'location_id');

CREATE TABLE purchasing.supplier_return_lines (
  tenant_id    uuid           NOT NULL,
  id           uuid           NOT NULL DEFAULT uuidv7(),
  return_id    uuid           NOT NULL,
  line_no      integer        NOT NULL,
  variant_id   uuid           NOT NULL,
  lot_id       uuid,
  serial_id    uuid,
  qty          numeric(18,4)  NOT NULL CHECK (qty > 0),          -- base UoM
  unit_cost    numeric(19,4),
  created_at   timestamptz    NOT NULL DEFAULT now(),
  updated_at   timestamptz    NOT NULL DEFAULT now(),
  created_by   uuid           DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, return_id, line_no),
  FOREIGN KEY (tenant_id, return_id)  REFERENCES purchasing.supplier_returns (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, lot_id)     REFERENCES inventory.stock_lots (tenant_id, id),
  FOREIGN KEY (tenant_id, serial_id)  REFERENCES inventory.serial_numbers (tenant_id, id)
);
CREATE TRIGGER trg_guard BEFORE INSERT OR UPDATE OR DELETE ON purchasing.supplier_return_lines
  FOR EACH ROW EXECUTE FUNCTION app.tg_guard_document_line('purchasing.supplier_returns', 'return_id');
SELECT app.register_table('purchasing.supplier_return_lines');

-- Deferred FKs from Phase 2.
ALTER TABLE inventory.replenishment_rules ADD CONSTRAINT fk_replenishment_supplier
  FOREIGN KEY (tenant_id, preferred_supplier_id) REFERENCES purchasing.suppliers (tenant_id, id);
ALTER TABLE inventory.stock_lots ADD CONSTRAINT fk_lots_supplier
  FOREIGN KEY (tenant_id, supplier_id) REFERENCES purchasing.suppliers (tenant_id, id);

-- ------------------------------------------------------------------ functions --
-- +goose StatementBegin
-- Remaining open quantity of a PO line in base units.
CREATE FUNCTION purchasing.po_line_open_base(l purchasing.purchase_order_lines)
RETURNS numeric LANGUAGE sql IMMUTABLE AS $$
  SELECT greatest(l.qty_ordered - l.qty_received - l.qty_cancelled, 0) * l.factor_to_base
$$;

-- Adjust on_order (variant-level balance row) at a location.
CREATE FUNCTION inventory.adjust_on_order(p_location_id uuid, p_variant_id uuid, p_delta numeric)
RETURNS void LANGUAGE sql AS $$
  INSERT INTO inventory.stock_balances AS b (tenant_id, location_id, variant_id, lot_id, on_order)
  VALUES (app.current_tenant_id(), p_location_id, p_variant_id, NULL, greatest(p_delta, 0))
  ON CONFLICT ON CONSTRAINT uq_stock_balances_key
  DO UPDATE SET on_order = greatest(b.on_order + p_delta, 0), updated_at = now()
$$;

-- PO state machine. p_action: submit | approve | send | cancel | close
-- approve puts the open quantity on order; cancel/close take what is left off.
CREATE FUNCTION purchasing.po_transition(p_id uuid, p_action text)
RETURNS purchasing.purchase_orders LANGUAGE plpgsql AS $$
DECLARE
  h purchasing.purchase_orders%ROWTYPE; l purchasing.purchase_order_lines%ROWTYPE; v_to text;
BEGIN
  SELECT * INTO h FROM purchasing.purchase_orders WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'purchase order % not found', p_id; END IF;
  v_to := CASE
    WHEN p_action = 'submit'  AND h.status = 'draft'                    THEN 'submitted'
    WHEN p_action = 'approve' AND h.status IN ('draft','submitted')     THEN 'approved'
    WHEN p_action = 'send'    AND h.status = 'approved'                 THEN 'sent'
    WHEN p_action = 'cancel'  AND h.status IN ('draft','submitted','approved','sent') THEN 'cancelled'
    WHEN p_action = 'close'   AND h.status IN ('approved','sent','partially_received','received') THEN 'closed'
  END;
  IF v_to IS NULL THEN RAISE EXCEPTION 'cannot % a purchase order that is %', p_action, h.status; END IF;
  IF p_action IN ('submit','approve') AND NOT EXISTS (
       SELECT 1 FROM purchasing.purchase_order_lines WHERE tenant_id = h.tenant_id AND po_id = h.id) THEN
    RAISE EXCEPTION 'purchase order has no lines';
  END IF;

  PERFORM app.begin_posting();
  FOR l IN SELECT * FROM purchasing.purchase_order_lines WHERE tenant_id = h.tenant_id AND po_id = h.id LOOP
    IF v_to = 'approved' THEN
      PERFORM inventory.adjust_on_order(h.ship_to_location_id, l.variant_id, purchasing.po_line_open_base(l));
    ELSIF v_to IN ('cancelled','closed') AND h.status NOT IN ('draft','submitted') THEN
      PERFORM inventory.adjust_on_order(h.ship_to_location_id, l.variant_id, -purchasing.po_line_open_base(l));
      UPDATE purchasing.purchase_order_lines
         SET qty_cancelled = greatest(qty_ordered - qty_received, 0)
       WHERE tenant_id = l.tenant_id AND id = l.id;
    END IF;
  END LOOP;
  UPDATE purchasing.purchase_orders SET
         status = v_to,
         doc_no = COALESCE(doc_no, CASE WHEN v_to IN ('submitted','approved')
                                        THEN org.issue_document_number('purchase_order', ship_to_location_id) END),
         submitted_at = CASE WHEN v_to = 'submitted' THEN now() ELSE submitted_at END,
         approved_at  = CASE WHEN v_to = 'approved' THEN now() ELSE approved_at END,
         approved_by  = CASE WHEN v_to = 'approved' THEN app.current_user_id() ELSE approved_by END,
         sent_at      = CASE WHEN v_to = 'sent' THEN now() ELSE sent_at END,
         closed_at    = CASE WHEN v_to IN ('closed','cancelled') THEN now() ELSE closed_at END,
         subtotal     = (SELECT COALESCE(sum(line_total), 0) FROM purchasing.purchase_order_lines
                          WHERE tenant_id = h.tenant_id AND po_id = h.id)
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- Post a goods receipt: lots are found or created, serials registered, stock
-- received at landed cost converted to the location currency per base unit.
CREATE FUNCTION purchasing.post_goods_receipt(p_id uuid)
RETURNS purchasing.goods_receipts LANGUAGE plpgsql AS $$
DECLARE
  h purchasing.goods_receipts%ROWTYPE; po purchasing.purchase_orders%ROWTYPE;
  l record; v_lot uuid; v_qty_base numeric; v_cost_base numeric; v_sn text; v_serial uuid;
  v_factor numeric; v_loc_ccy char(3); pl purchasing.purchase_order_lines%ROWTYPE; v_open boolean;
BEGIN
  SELECT * INTO h FROM purchasing.goods_receipts WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'goods receipt % not found', p_id; END IF;
  IF h.status <> 'draft' THEN RAISE EXCEPTION 'goods receipt is %, not draft', h.status; END IF;
  IF h.po_id IS NOT NULL THEN
    SELECT * INTO po FROM purchasing.purchase_orders WHERE tenant_id = h.tenant_id AND id = h.po_id FOR UPDATE;
    IF po.status NOT IN ('approved','sent','partially_received') THEN
      RAISE EXCEPTION 'purchase order is %; only approved/sent orders can be received', po.status;
    END IF;
  END IF;
  SELECT currency_code INTO v_loc_ccy FROM org.locations WHERE tenant_id = h.tenant_id AND id = h.location_id;

  PERFORM app.begin_posting();
  FOR l IN SELECT gl.*, p.id AS product_id, p.base_uom_id, p.tracking_mode, p.shelf_life_days
             FROM purchasing.goods_receipt_lines gl
             JOIN catalog.product_variants v ON v.tenant_id = gl.tenant_id AND v.id = gl.variant_id
             JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
            WHERE gl.tenant_id = h.tenant_id AND gl.receipt_id = h.id ORDER BY gl.line_no
  LOOP
    v_factor := catalog.convert_qty(l.product_id, 1, l.uom_id, l.base_uom_id);
    IF v_factor IS NULL THEN RAISE EXCEPTION 'line %: unit cannot be converted to the base unit', l.line_no; END IF;
    v_qty_base := l.qty * v_factor;
    v_cost_base := round((l.unit_cost + l.landed_cost) * h.fx_rate / v_factor, 4);

    v_lot := NULL;
    IF l.tracking_mode = 'lot' THEN
      IF COALESCE(l.lot_no, '') = '' THEN RAISE EXCEPTION 'line %: lot number is required', l.line_no; END IF;
      INSERT INTO inventory.stock_lots AS sl (tenant_id, variant_id, lot_no, expiry_date, manufactured_on, supplier_id, unit_cost, currency_code)
      VALUES (h.tenant_id, l.variant_id, l.lot_no,
              COALESCE(l.expiry_date, CASE WHEN l.shelf_life_days IS NOT NULL THEN current_date + l.shelf_life_days END),
              l.manufactured_on, h.supplier_id, v_cost_base, v_loc_ccy)
      ON CONFLICT (tenant_id, variant_id, lot_no) DO UPDATE SET expiry_date = COALESCE(sl.expiry_date, EXCLUDED.expiry_date)
      RETURNING id INTO v_lot;
      UPDATE purchasing.goods_receipt_lines SET lot_id = v_lot WHERE tenant_id = l.tenant_id AND id = l.id;
    END IF;

    IF l.tracking_mode = 'serial' THEN
      IF COALESCE(array_length(l.serial_nos, 1), 0) <> v_qty_base THEN
        RAISE EXCEPTION 'line %: % serial numbers given for % units', l.line_no, COALESCE(array_length(l.serial_nos, 1), 0), v_qty_base;
      END IF;
      FOREACH v_sn IN ARRAY l.serial_nos LOOP
        INSERT INTO inventory.serial_numbers AS s (tenant_id, variant_id, serial_no, lot_id)
        VALUES (h.tenant_id, l.variant_id, v_sn, v_lot)
        ON CONFLICT (tenant_id, variant_id, serial_no) DO UPDATE SET lot_id = COALESCE(s.lot_id, EXCLUDED.lot_id)
        RETURNING id INTO v_serial;
        PERFORM inventory.post_movement(
          p_location_id => h.location_id, p_variant_id => l.variant_id, p_qty => 1, p_movement_type => 'receipt',
          p_unit_cost => v_cost_base, p_lot_id => v_lot, p_serial_id => v_serial,
          p_source_doc_type => 'goods_receipt', p_source_doc_id => h.id, p_source_line_id => l.id);
      END LOOP;
    ELSE
      PERFORM inventory.post_movement(
        p_location_id => h.location_id, p_variant_id => l.variant_id, p_qty => v_qty_base, p_movement_type => 'receipt',
        p_unit_cost => v_cost_base, p_lot_id => v_lot, p_uom_id => l.uom_id, p_qty_in_uom => l.qty,
        p_source_doc_type => 'goods_receipt', p_source_doc_id => h.id, p_source_line_id => l.id);
    END IF;

    IF l.po_line_id IS NOT NULL THEN
      SELECT * INTO pl FROM purchasing.purchase_order_lines WHERE tenant_id = h.tenant_id AND id = l.po_line_id FOR UPDATE;
      IF pl.po_id IS DISTINCT FROM h.po_id THEN RAISE EXCEPTION 'line %: PO line belongs to another order', l.line_no; END IF;
      -- take received base units off order (never below zero)
      PERFORM inventory.adjust_on_order(h.location_id, l.variant_id, -least(v_qty_base, purchasing.po_line_open_base(pl)));
      UPDATE purchasing.purchase_order_lines
         SET qty_received = qty_received + v_qty_base / factor_to_base
       WHERE tenant_id = pl.tenant_id AND id = pl.id;
    END IF;
  END LOOP;

  IF h.po_id IS NOT NULL THEN
    SELECT bool_or(qty_received + qty_cancelled < qty_ordered) INTO v_open
      FROM purchasing.purchase_order_lines WHERE tenant_id = h.tenant_id AND po_id = h.po_id;
    UPDATE purchasing.purchase_orders SET status = CASE WHEN v_open THEN 'partially_received' ELSE 'received' END
     WHERE tenant_id = h.tenant_id AND id = h.po_id;
  END IF;
  UPDATE purchasing.goods_receipts
     SET status = 'posted', received_at = now(), posted_by = app.current_user_id(),
         doc_no = COALESCE(doc_no, org.issue_document_number('goods_receipt', location_id))
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.emit_event('goods_receipt', h.id, 'purchasing.received',
                         jsonb_build_object('receipt_id', h.id, 'po_id', h.po_id, 'location_id', h.location_id));
  PERFORM app.end_posting();
  RETURN h;
END $$;

CREATE FUNCTION purchasing.post_supplier_return(p_id uuid)
RETURNS purchasing.supplier_returns LANGUAGE plpgsql AS $$
DECLARE h purchasing.supplier_returns%ROWTYPE; l record;
BEGIN
  SELECT * INTO h FROM purchasing.supplier_returns WHERE tenant_id = app.current_tenant_id() AND id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'supplier return % not found', p_id; END IF;
  IF h.status <> 'draft' THEN RAISE EXCEPTION 'supplier return is %, not draft', h.status; END IF;
  PERFORM app.begin_posting();
  FOR l IN SELECT * FROM purchasing.supplier_return_lines WHERE tenant_id = h.tenant_id AND return_id = h.id ORDER BY line_no LOOP
    IF l.lot_id IS NULL AND l.serial_id IS NULL THEN
      PERFORM inventory.post_movement_fefo(h.location_id, l.variant_id, -l.qty, 'supplier_return',
                                           'supplier_return', h.id, l.id);
    ELSE
      PERFORM inventory.post_movement(
        p_location_id => h.location_id, p_variant_id => l.variant_id, p_qty => -l.qty,
        p_movement_type => 'supplier_return', p_unit_cost => l.unit_cost, p_lot_id => l.lot_id,
        p_serial_id => l.serial_id, p_source_doc_type => 'supplier_return', p_source_doc_id => h.id,
        p_source_line_id => l.id);
    END IF;
  END LOOP;
  UPDATE purchasing.supplier_returns
     SET status = 'posted', posted_at = now(),
         doc_no = COALESCE(doc_no, org.issue_document_number('supplier_return', location_id))
   WHERE tenant_id = h.tenant_id AND id = h.id RETURNING * INTO h;
  PERFORM app.end_posting();
  RETURN h;
END $$;

-- Draft POs (grouped by supplier) and transfers (grouped by source) for every
-- variant below its reorder point at a location. Quantities in purchase UoM,
-- rounded up to the supplier's MOQ and pack multiple.
CREATE FUNCTION purchasing.generate_suggested_orders(p_location_id uuid)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  r record; si purchasing.supplier_items%ROWTYPE; v_prod uuid; v_base uuid; v_factor numeric;
  v_qty numeric; v_po uuid; v_tr uuid; v_pos jsonb := '{}'; v_trs jsonb := '{}'; v_ccy char(3); v_line integer;
BEGIN
  SELECT currency_code INTO v_ccy FROM org.locations WHERE tenant_id = app.current_tenant_id() AND id = p_location_id;
  FOR r IN SELECT * FROM inventory.replenishment_status(p_location_id) WHERE needs_order AND suggested_qty > 0 LOOP
    IF r.source_location_id IS NOT NULL THEN                                   -- transfer-based replenishment
      v_tr := (v_trs ->> r.source_location_id::text)::uuid;
      IF v_tr IS NULL THEN
        INSERT INTO inventory.stock_transfers (tenant_id, source_location_id, dest_location_id, notes)
        VALUES (app.current_tenant_id(), r.source_location_id, p_location_id, 'suggested replenishment')
        RETURNING id INTO v_tr;
        v_trs := v_trs || jsonb_build_object(r.source_location_id::text, v_tr);
      END IF;
      SELECT COALESCE(max(line_no), 0) + 1 INTO v_line FROM inventory.stock_transfer_lines
       WHERE tenant_id = app.current_tenant_id() AND transfer_id = v_tr;
      INSERT INTO inventory.stock_transfer_lines (tenant_id, transfer_id, line_no, variant_id, qty_requested)
      VALUES (app.current_tenant_id(), v_tr, v_line, r.variant_id, r.suggested_qty);
      CONTINUE;
    END IF;

    SELECT * INTO si FROM purchasing.supplier_items
     WHERE tenant_id = app.current_tenant_id() AND variant_id = r.variant_id
       AND valid_from <= now() AND (valid_to IS NULL OR valid_to > now())
       AND (r.preferred_supplier_id IS NULL OR supplier_id = r.preferred_supplier_id)
     ORDER BY (supplier_id = r.preferred_supplier_id) DESC NULLS LAST, is_preferred DESC, cost
     LIMIT 1;
    IF NOT FOUND THEN CONTINUE; END IF;                                        -- no supplier: skip
    SELECT p.id, p.base_uom_id INTO v_prod, v_base FROM catalog.product_variants v
      JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
     WHERE v.tenant_id = app.current_tenant_id() AND v.id = r.variant_id;
    v_factor := catalog.convert_qty(v_prod, 1, si.purchase_uom_id, v_base);
    v_qty := greatest(si.moq, ceil((r.suggested_qty / v_factor) / si.pack_multiple) * si.pack_multiple);

    v_po := (v_pos ->> si.supplier_id::text)::uuid;
    IF v_po IS NULL THEN
      INSERT INTO purchasing.purchase_orders (tenant_id, ship_to_location_id, supplier_id, currency_code, fx_rate, source,
                                              expected_at)
      VALUES (app.current_tenant_id(), p_location_id, si.supplier_id, si.currency_code,
              COALESCE(finance.rate_at(si.currency_code, v_ccy), 1), 'suggested',
              now() + make_interval(days => COALESCE(si.lead_time_days, r.lead_time_days,
                       (SELECT lead_time_days FROM purchasing.suppliers WHERE tenant_id = si.tenant_id AND id = si.supplier_id))))
      RETURNING id INTO v_po;
      v_pos := v_pos || jsonb_build_object(si.supplier_id::text, v_po);
    END IF;
    SELECT COALESCE(max(line_no), 0) + 1 INTO v_line FROM purchasing.purchase_order_lines
     WHERE tenant_id = app.current_tenant_id() AND po_id = v_po;
    INSERT INTO purchasing.purchase_order_lines (tenant_id, po_id, line_no, variant_id, uom_id, qty_ordered, unit_cost, supplier_sku)
    VALUES (app.current_tenant_id(), v_po, v_line, r.variant_id, si.purchase_uom_id, v_qty, si.cost, si.supplier_sku);
  END LOOP;
  RETURN jsonb_build_object(
    'purchase_orders', COALESCE((SELECT jsonb_agg(value) FROM jsonb_each(v_pos)), '[]'),
    'transfers',       COALESCE((SELECT jsonb_agg(value) FROM jsonb_each(v_trs)), '[]'));
END $$;
-- +goose StatementEnd

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('purchasing.receive', 'retail_core', 'Receive goods and post supplier returns');

-- +goose Down
DELETE FROM iam.permissions WHERE code = 'purchasing.receive';
DROP FUNCTION IF EXISTS purchasing.generate_suggested_orders(uuid);
DROP FUNCTION IF EXISTS purchasing.post_supplier_return(uuid);
DROP FUNCTION IF EXISTS purchasing.post_goods_receipt(uuid);
DROP FUNCTION IF EXISTS purchasing.po_transition(uuid, text);
DROP FUNCTION IF EXISTS inventory.adjust_on_order(uuid, uuid, numeric);
DROP FUNCTION IF EXISTS purchasing.po_line_open_base(purchasing.purchase_order_lines);
ALTER TABLE inventory.stock_lots DROP CONSTRAINT IF EXISTS fk_lots_supplier;
ALTER TABLE inventory.replenishment_rules DROP CONSTRAINT IF EXISTS fk_replenishment_supplier;
DROP TABLE IF EXISTS purchasing.supplier_return_lines, purchasing.supplier_returns, purchasing.goods_receipt_lines,
  purchasing.goods_receipts, purchasing.purchase_order_lines, purchasing.purchase_orders, purchasing.supplier_items,
  purchasing.supplier_contacts, purchasing.suppliers CASCADE;
DROP FUNCTION IF EXISTS purchasing.tg_po_line_factor(), purchasing.tg_po_legal_entity();
DROP SCHEMA IF EXISTS purchasing CASCADE;
