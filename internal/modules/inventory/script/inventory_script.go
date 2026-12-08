// Package script: inventory SQL. Stock only ever changes through the DB
// functions (inventory.post_movement, post_adjustment, ship_transfer, ...);
// RLS applies tenant isolation and the restrictive location scope.
package script

const ListBalances = `
SELECT b.location_id, b.variant_id, v.sku::text AS sku, COALESCE(v.name, p.name) AS name,
       b.lot_id, l.lot_no::text AS lot_no, l.expiry_date,
       b.on_hand, b.reserved, b.available, b.on_order, b.avg_cost, b.last_movement_at
  FROM inventory.stock_balances b
  JOIN catalog.product_variants v ON v.tenant_id = b.tenant_id AND v.id = b.variant_id
  JOIN catalog.products p         ON p.tenant_id = v.tenant_id AND p.id = v.product_id
  LEFT JOIN inventory.stock_lots l ON l.tenant_id = b.tenant_id AND l.id = b.lot_id
 WHERE b.tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR b.location_id = ?)
   AND (?::uuid IS NULL OR b.variant_id = ?)
   AND (NOT ?::boolean OR b.on_hand <> 0 OR b.reserved <> 0)
 ORDER BY v.sku, l.expiry_date NULLS LAST
 LIMIT ? OFFSET ?`

// business_date bounds let the planner prune partitions.
const ListMovements = `
SELECT id, business_date, location_id, variant_id, lot_id, serial_id, qty, unit_cost, total_cost,
       currency_code, movement_type, source_doc_type, source_doc_id, reason_code_id, occurred_at, created_by
  FROM inventory.stock_movements
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR location_id = ?)
   AND (?::uuid IS NULL OR variant_id = ?)
   AND (?::text IS NULL OR movement_type = ?)
   AND business_date >= COALESCE(?::date, current_date - 30)
   AND business_date <= COALESCE(?::date, current_date + 1)
 ORDER BY occurred_at DESC, id DESC
 LIMIT ? OFFSET ?`

// ------------------------------------------------------------ master data --

const ListReasonCodes = `
SELECT id, code::text AS code, name, direction, gl_account_hint, status
  FROM inventory.reason_codes WHERE tenant_id = app.current_tenant_id() ORDER BY code`

const InsertReasonCode = `
INSERT INTO inventory.reason_codes (tenant_id, code, name, direction, gl_account_hint)
VALUES (app.current_tenant_id(), ?, ?, ?, ?)
RETURNING id, code::text AS code, name, direction, gl_account_hint, status`

const lotCols = `id, variant_id, lot_no::text AS lot_no, expiry_date, manufactured_on, supplier_id,
       unit_cost, currency_code, status, version`

const ListLots = `
SELECT ` + lotCols + ` FROM inventory.stock_lots
 WHERE tenant_id = app.current_tenant_id() AND variant_id = ?
 ORDER BY expiry_date NULLS LAST, lot_no`

const InsertLot = `
INSERT INTO inventory.stock_lots (tenant_id, variant_id, lot_no, expiry_date, manufactured_on, unit_cost, currency_code)
VALUES (app.current_tenant_id(), ?, ?, ?::date, ?::date, ?, ?)
RETURNING ` + lotCols

const SetLotStatus = `
UPDATE inventory.stock_lots SET status = ?
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + lotCols

const LotExists = `SELECT EXISTS (SELECT 1 FROM inventory.stock_lots WHERE tenant_id = app.current_tenant_id() AND id = ?)`

const serialCols = `id, variant_id, serial_no::text AS serial_no, lot_id, status, current_location_id`

const ListSerials = `
SELECT ` + serialCols + ` FROM inventory.serial_numbers
 WHERE tenant_id = app.current_tenant_id() AND variant_id = ?
   AND (?::text IS NULL OR status = ?)
   AND (?::uuid IS NULL OR current_location_id = ?)
 ORDER BY serial_no
 LIMIT ? OFFSET ?`

const InsertSerials = `
INSERT INTO inventory.serial_numbers (tenant_id, variant_id, lot_id, serial_no)
SELECT app.current_tenant_id(), ?, ?, s FROM unnest(?::text[]) AS s
RETURNING ` + serialCols

// ------------------------------------------------------------ adjustments --

const adjustmentCols = `id, location_id, doc_no, business_date, reason_code_id, status, notes,
       posted_at, reversed_at, reversal_reason, created_at, version`

const ListAdjustments = `
SELECT ` + adjustmentCols + ` FROM inventory.stock_adjustments
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR location_id = ?) AND (?::text IS NULL OR status = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const GetAdjustment = `SELECT ` + adjustmentCols + ` FROM inventory.stock_adjustments
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const AdjustmentLines = `
SELECT id, line_no, variant_id, lot_id, serial_id, qty, unit_cost, reason_code_id, notes
  FROM inventory.stock_adjustment_lines
 WHERE tenant_id = app.current_tenant_id() AND adjustment_id = ? ORDER BY line_no`

const InsertAdjustment = `
INSERT INTO inventory.stock_adjustments (tenant_id, location_id, reason_code_id, notes)
VALUES (app.current_tenant_id(), ?, ?, ?) RETURNING id`

const InsertAdjustmentLine = `
INSERT INTO inventory.stock_adjustment_lines (tenant_id, adjustment_id, line_no, variant_id, lot_id, serial_id,
                                              qty, unit_cost, reason_code_id, notes)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?, ?, ?)`

const PostAdjustment = `SELECT id FROM inventory.post_adjustment(?)`
const ReverseAdjustment = `SELECT id FROM inventory.reverse_adjustment(?, ?)`

// -------------------------------------------------------------- transfers --

const transferCols = `id, doc_no, source_location_id, dest_location_id, transit_location_id, is_intercompany,
       status, expected_at, shipped_at, received_at, notes, created_at, version`

const ListTransfers = `
SELECT ` + transferCols + ` FROM inventory.stock_transfers
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR source_location_id = ? OR dest_location_id = ?)
   AND (?::text IS NULL OR status = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const GetTransfer = `SELECT ` + transferCols + ` FROM inventory.stock_transfers
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const TransferLines = `
SELECT id, line_no, variant_id, lot_id, serial_id, qty_requested, qty_shipped, qty_received, qty_variance, unit_cost
  FROM inventory.stock_transfer_lines
 WHERE tenant_id = app.current_tenant_id() AND transfer_id = ? ORDER BY line_no`

const InsertTransfer = `
INSERT INTO inventory.stock_transfers (tenant_id, source_location_id, dest_location_id, expected_at, notes)
VALUES (app.current_tenant_id(), ?, ?, ?, ?) RETURNING id`

const InsertTransferLine = `
INSERT INTO inventory.stock_transfer_lines (tenant_id, transfer_id, line_no, variant_id, lot_id, serial_id, qty_requested)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?)`

const ShipTransfer = `SELECT id FROM inventory.ship_transfer(?, ?::jsonb)`
const ReceiveTransfer = `SELECT id FROM inventory.receive_transfer(?, ?::jsonb, ?)`
const CancelTransfer = `SELECT id FROM inventory.cancel_transfer(?)`

// ----------------------------------------------------------------- counts --

const countCols = `id, doc_no, location_id, count_type, category_id, status, snapshot_at, posted_at, notes, created_at, version`

const ListCounts = `
SELECT ` + countCols + ` FROM inventory.stock_counts
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR location_id = ?) AND (?::text IS NULL OR status = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const GetCount = `SELECT ` + countCols + ` FROM inventory.stock_counts
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const CountLines = `
SELECT cl.id, cl.variant_id, v.sku::text AS sku, cl.lot_id, cl.system_qty, cl.counted_qty, cl.variance,
       cl.counted_at, cl.notes
  FROM inventory.stock_count_lines cl
  JOIN catalog.product_variants v ON v.tenant_id = cl.tenant_id AND v.id = cl.variant_id
 WHERE cl.tenant_id = app.current_tenant_id() AND cl.count_id = ?
 ORDER BY v.sku`

const InsertCount = `
INSERT INTO inventory.stock_counts (tenant_id, location_id, count_type, category_id, notes)
VALUES (app.current_tenant_id(), ?, ?, ?, ?) RETURNING id`

const InsertCountVariants = `
INSERT INTO inventory.stock_count_lines (tenant_id, count_id, variant_id)
SELECT app.current_tenant_id(), ?, v FROM unnest(?::uuid[]) AS v
ON CONFLICT ON CONSTRAINT uq_count_lines DO NOTHING`

// Enter a counted quantity; a line added while counting freezes the
// system quantity at the time it is added.
const UpsertCountEntry = `
INSERT INTO inventory.stock_count_lines AS cl (tenant_id, count_id, variant_id, lot_id, system_qty, counted_qty,
                                               counted_by, counted_at, notes)
SELECT app.current_tenant_id(), c.id, ?, ?,
       CASE WHEN c.status = 'counting' THEN COALESCE((SELECT b.on_hand FROM inventory.stock_balances b
              WHERE b.tenant_id = c.tenant_id AND b.location_id = c.location_id
                AND b.variant_id = ?::uuid AND b.lot_id IS NOT DISTINCT FROM ?::uuid), 0) END,
       ?, app.current_user_id(), now(), ?
  FROM inventory.stock_counts c
 WHERE c.tenant_id = app.current_tenant_id() AND c.id = ?
ON CONFLICT ON CONSTRAINT uq_count_lines DO UPDATE
   SET counted_qty = EXCLUDED.counted_qty, counted_by = EXCLUDED.counted_by,
       counted_at = EXCLUDED.counted_at, notes = COALESCE(EXCLUDED.notes, cl.notes)`

const UpdateCountEntryByLine = `
UPDATE inventory.stock_count_lines
   SET counted_qty = ?, counted_by = app.current_user_id(), counted_at = now(), notes = COALESCE(?, notes)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND count_id = ?`

const StartCount = `SELECT id FROM inventory.start_count(?)`
const SubmitCount = `SELECT id FROM inventory.submit_count(?)`
const PostCount = `SELECT id FROM inventory.post_count(?)`
const CancelCount = `SELECT id FROM inventory.cancel_count(?)`

// ----------------------------------------------------------- reservations --

const reservationCols = `id, location_id, variant_id, qty, status, expires_at, source_doc_type, source_doc_id, closed_at, created_at`

const ListReservations = `
SELECT ` + reservationCols + ` FROM inventory.stock_reservations
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR location_id = ?) AND (?::text IS NULL OR status = ?)
   AND (?::text IS NULL OR source_doc_type = ?) AND (?::uuid IS NULL OR source_doc_id = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const Reserve = `SELECT ` + reservationCols + ` FROM inventory.reserve_stock(?, ?, ?, ?, ?, ?)`
const Release = `SELECT ` + reservationCols + ` FROM inventory.release_reservation(?, ?)`

// ---------------------------------------------------------- replenishment --

const ruleCols = `id, org_unit_id, variant_id, min_qty, max_qty, reorder_point, reorder_qty, safety_stock,
       review_cycle_days, lead_time_days, preferred_supplier_id, source_location_id, is_active, version`

const ListRules = `
SELECT ` + ruleCols + ` FROM inventory.replenishment_rules
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR org_unit_id = ?) AND (?::uuid IS NULL OR variant_id = ?)
 ORDER BY variant_id LIMIT ? OFFSET ?`

const UpsertRule = `
INSERT INTO inventory.replenishment_rules AS r (tenant_id, org_unit_id, variant_id, min_qty, max_qty, reorder_point,
       reorder_qty, safety_stock, review_cycle_days, lead_time_days, preferred_supplier_id, source_location_id, is_active)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, COALESCE(?, 0), ?, ?, ?, ?, COALESCE(?, true))
ON CONFLICT (tenant_id, org_unit_id, variant_id) DO UPDATE SET
       min_qty = EXCLUDED.min_qty, max_qty = EXCLUDED.max_qty, reorder_point = EXCLUDED.reorder_point,
       reorder_qty = EXCLUDED.reorder_qty, safety_stock = EXCLUDED.safety_stock,
       review_cycle_days = EXCLUDED.review_cycle_days, lead_time_days = EXCLUDED.lead_time_days,
       preferred_supplier_id = EXCLUDED.preferred_supplier_id, source_location_id = EXCLUDED.source_location_id,
       is_active = EXCLUDED.is_active
RETURNING ` + ruleCols

const ReplenishmentStatus = `
SELECT variant_id, on_hand, reserved, on_order, stock_position, reorder_point, max_qty,
       preferred_supplier_id, source_location_id, needs_order, suggested_qty
  FROM inventory.replenishment_status(?)
 ORDER BY needs_order DESC, variant_id`

const ExpiringLots = `
SELECT location_id, variant_id, lot_id, lot_no::text AS lot_no, expiry_date, status, on_hand, days_to_expiry
  FROM inventory.v_expiring_lots
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR location_id = ?)
   AND days_to_expiry <= ?
 ORDER BY expiry_date, location_id
 LIMIT ? OFFSET ?`
