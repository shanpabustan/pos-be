-- +goose Up
-- =============================================================================
-- 00010 INVENTORY REPLENISHMENT + FEFO
-- Replenishment rules inherited down the org tree (nearest node wins), FEFO
-- lot allocation, FEFO-aware outbound posting, replenishment status, and the
-- expiring-lots view.
-- =============================================================================

CREATE TABLE inventory.replenishment_rules (
  tenant_id              uuid           NOT NULL,
  id                     uuid           NOT NULL DEFAULT uuidv7(),
  org_unit_id            uuid           NOT NULL,             -- applies to this node and below
  variant_id             uuid           NOT NULL,
  min_qty                numeric(18,4),
  max_qty                numeric(18,4),
  reorder_point          numeric(18,4),
  reorder_qty            numeric(18,4),
  safety_stock           numeric(18,4)  NOT NULL DEFAULT 0,
  review_cycle_days      integer        CHECK (review_cycle_days IS NULL OR review_cycle_days > 0),
  lead_time_days         integer        CHECK (lead_time_days IS NULL OR lead_time_days >= 0),
  preferred_supplier_id  uuid,                                -- FK added in Phase 4
  source_location_id     uuid,                                -- transfer-based replenishment
  is_active              boolean        NOT NULL DEFAULT true,
  created_at             timestamptz    NOT NULL DEFAULT now(),
  updated_at             timestamptz    NOT NULL DEFAULT now(),
  created_by             uuid           DEFAULT app.current_user_id(),
  updated_by             uuid,
  version                integer        NOT NULL DEFAULT 1,
  change_seq             bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, org_unit_id, variant_id),
  FOREIGN KEY (tenant_id, org_unit_id)        REFERENCES org.org_units (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id)         REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, source_location_id) REFERENCES org.locations (tenant_id, id),
  CHECK (max_qty IS NULL OR min_qty IS NULL OR max_qty >= min_qty),
  CHECK (reorder_qty IS NULL OR reorder_qty > 0)
);
CREATE INDEX ix_replenishment_variant ON inventory.replenishment_rules (tenant_id, variant_id);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF org_unit_id ON inventory.replenishment_rules
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('inventory.replenishment', 'override', 'org_unit_id');
SELECT app.register_table('inventory.replenishment_rules');

-- +goose StatementBegin
-- Rule for a location: the active rule on the nearest ancestor-or-self node.
CREATE FUNCTION inventory.effective_replenishment(p_location_id uuid, p_variant_id uuid)
RETURNS SETOF inventory.replenishment_rules LANGUAGE sql STABLE AS $$
  SELECT r.*
    FROM org.locations l
    JOIN org.org_units lu ON lu.tenant_id = l.tenant_id AND lu.id = l.org_unit_id
    JOIN org.org_units ru ON ru.tenant_id = l.tenant_id AND ru.path @> lu.path
    JOIN inventory.replenishment_rules r ON r.tenant_id = ru.tenant_id AND r.org_unit_id = ru.id
   WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id
     AND r.variant_id = p_variant_id AND r.is_active
   ORDER BY ru.depth DESC
   LIMIT 1
$$;

-- Lots to consume for qty, earliest expiry first. Skips expired, quarantined,
-- recalled lots. Returns what is available (may be less than requested).
CREATE FUNCTION inventory.fefo_allocate(p_location_id uuid, p_variant_id uuid, p_qty numeric)
RETURNS TABLE (lot_id uuid, lot_no citext, expiry_date date, qty numeric)
LANGUAGE sql STABLE AS $$
  WITH c AS (
    SELECT b.lot_id, l.lot_no, l.expiry_date, b.on_hand AS avail,
           sum(b.on_hand) OVER (ORDER BY l.expiry_date NULLS LAST, l.created_at, l.id) AS cum
      FROM inventory.stock_balances b
      JOIN inventory.stock_lots l ON l.tenant_id = b.tenant_id AND l.id = b.lot_id
     WHERE b.tenant_id = app.current_tenant_id() AND b.location_id = p_location_id
       AND b.variant_id = p_variant_id AND b.on_hand > 0
       AND l.status = 'active'
       AND (l.expiry_date IS NULL OR l.expiry_date >= org.location_business_date(p_location_id)))
  SELECT c.lot_id, c.lot_no, c.expiry_date, least(c.avail, p_qty - (c.cum - c.avail))
    FROM c WHERE c.cum - c.avail < p_qty
   ORDER BY c.cum
$$;

-- Outbound posting that picks lots by FEFO when the variant is lot-tracked
-- and no lot was given. Non-lot variants post a single movement.
CREATE FUNCTION inventory.post_movement_fefo(
  p_location_id uuid, p_variant_id uuid, p_qty numeric, p_movement_type text,
  p_source_doc_type text DEFAULT NULL, p_source_doc_id uuid DEFAULT NULL, p_source_line_id uuid DEFAULT NULL,
  p_reason_code_id uuid DEFAULT NULL, p_business_date date DEFAULT NULL, p_occurred_at timestamptz DEFAULT now())
RETURNS SETOF inventory.stock_movements LANGUAGE plpgsql AS $$
DECLARE
  v_tracking text; a record; v_total numeric := 0;
BEGIN
  SELECT p.tracking_mode INTO v_tracking
    FROM catalog.product_variants v JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
   WHERE v.tenant_id = app.current_tenant_id() AND v.id = p_variant_id;

  IF v_tracking IS DISTINCT FROM 'lot' OR p_qty > 0 THEN
    RETURN NEXT inventory.post_movement(
      p_location_id => p_location_id, p_variant_id => p_variant_id, p_qty => p_qty,
      p_movement_type => p_movement_type, p_source_doc_type => p_source_doc_type,
      p_source_doc_id => p_source_doc_id, p_source_line_id => p_source_line_id,
      p_reason_code_id => p_reason_code_id, p_business_date => p_business_date, p_occurred_at => p_occurred_at);
    RETURN;
  END IF;

  FOR a IN SELECT * FROM inventory.fefo_allocate(p_location_id, p_variant_id, -p_qty) LOOP
    v_total := v_total + a.qty;
    RETURN NEXT inventory.post_movement(
      p_location_id => p_location_id, p_variant_id => p_variant_id, p_qty => -a.qty,
      p_movement_type => p_movement_type, p_lot_id => a.lot_id, p_source_doc_type => p_source_doc_type,
      p_source_doc_id => p_source_doc_id, p_source_line_id => p_source_line_id,
      p_reason_code_id => p_reason_code_id, p_business_date => p_business_date, p_occurred_at => p_occurred_at);
  END LOOP;
  IF v_total < -p_qty THEN
    RAISE EXCEPTION 'insufficient sellable lot stock for variant %: need %, have %', p_variant_id, -p_qty, v_total;
  END IF;
END $$;

-- Replenishment need per variant at a location (feeds suggested orders).
-- position = available + on_order; order when position <= reorder point
-- (or < min); suggest up to max_qty, else reorder_qty.
CREATE FUNCTION inventory.replenishment_status(p_location_id uuid)
RETURNS TABLE (variant_id uuid, on_hand numeric, reserved numeric, on_order numeric, stock_position numeric,
               reorder_point numeric, min_qty numeric, max_qty numeric, reorder_qty numeric,
               preferred_supplier_id uuid, source_location_id uuid, lead_time_days integer,
               needs_order boolean, suggested_qty numeric)
LANGUAGE sql STABLE AS $$
  WITH loc AS (
    SELECT l.id, lu.path FROM org.locations l
      JOIN org.org_units lu ON lu.tenant_id = l.tenant_id AND lu.id = l.org_unit_id
     WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id),
  rules AS (
    SELECT DISTINCT ON (r.variant_id) r.*
      FROM loc
      JOIN org.org_units ru ON ru.tenant_id = app.current_tenant_id() AND ru.path @> loc.path
      JOIN inventory.replenishment_rules r ON r.tenant_id = ru.tenant_id AND r.org_unit_id = ru.id AND r.is_active
     ORDER BY r.variant_id, ru.depth DESC),
  bal AS (
    SELECT b.variant_id, sum(b.on_hand) AS on_hand, sum(b.reserved) AS reserved, sum(b.on_order) AS on_order
      FROM inventory.stock_balances b
     WHERE b.tenant_id = app.current_tenant_id() AND b.location_id = p_location_id
     GROUP BY b.variant_id),
  x AS (
    SELECT r.variant_id, COALESCE(b.on_hand, 0) AS on_hand, COALESCE(b.reserved, 0) AS reserved,
           COALESCE(b.on_order, 0) AS on_order,
           COALESCE(b.on_hand, 0) - COALESCE(b.reserved, 0) + COALESCE(b.on_order, 0) AS pos,
           COALESCE(r.reorder_point, r.min_qty, 0) + r.safety_stock AS trigger_at,
           r.reorder_point, r.min_qty, r.max_qty, r.reorder_qty, r.preferred_supplier_id,
           r.source_location_id, r.lead_time_days
      FROM rules r LEFT JOIN bal b ON b.variant_id = r.variant_id)
  SELECT x.variant_id, x.on_hand, x.reserved, x.on_order, x.pos, x.reorder_point, x.min_qty, x.max_qty,
         x.reorder_qty, x.preferred_supplier_id, x.source_location_id, x.lead_time_days,
         x.pos <= x.trigger_at,
         CASE WHEN x.pos > x.trigger_at THEN 0
              WHEN x.max_qty IS NOT NULL THEN greatest(x.max_qty - x.pos, 0)
              ELSE COALESCE(x.reorder_qty, greatest(x.trigger_at - x.pos, 0)) END
    FROM x
$$;
-- +goose StatementEnd

-- Lots on hand with days to expiry. security_invoker => RLS of the caller applies.
CREATE VIEW inventory.v_expiring_lots WITH (security_invoker = true) AS
SELECT b.tenant_id, b.location_id, b.variant_id, l.id AS lot_id, l.lot_no, l.expiry_date, l.status,
       b.on_hand, (l.expiry_date - current_date) AS days_to_expiry
  FROM inventory.stock_balances b
  JOIN inventory.stock_lots l ON l.tenant_id = b.tenant_id AND l.id = b.lot_id
 WHERE b.on_hand > 0 AND l.expiry_date IS NOT NULL;
GRANT SELECT ON inventory.v_expiring_lots TO app_user, app_readonly, app_platform;

-- +goose Down
DROP VIEW IF EXISTS inventory.v_expiring_lots;
DROP FUNCTION IF EXISTS inventory.replenishment_status(uuid);
DROP FUNCTION IF EXISTS inventory.post_movement_fefo(uuid, uuid, numeric, text, text, uuid, uuid, uuid, date, timestamptz);
DROP FUNCTION IF EXISTS inventory.fefo_allocate(uuid, uuid, numeric);
DROP FUNCTION IF EXISTS inventory.effective_replenishment(uuid, uuid);
DROP TABLE IF EXISTS inventory.replenishment_rules CASCADE;
