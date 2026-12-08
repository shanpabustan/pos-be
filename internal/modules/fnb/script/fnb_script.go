// Package script: F&B SQL. Tab life cycle runs through fnb.* DB functions.
package script

const ListAreas = `SELECT id, location_id, code::text AS code, name, sort_order FROM fnb.dining_areas
 WHERE tenant_id = app.current_tenant_id() AND location_id = ? AND status = 'active' ORDER BY sort_order, code`

const InsertArea = `INSERT INTO fnb.dining_areas (tenant_id, location_id, code, name, sort_order)
VALUES (app.current_tenant_id(), ?, ?, ?, ?) RETURNING id, location_id, code::text AS code, name, sort_order`

const tableCols = `t.id, t.location_id, t.area_id, t.code::text AS code, t.capacity, t.status, t.pos_x, t.pos_y, t.version,
       (SELECT o.id FROM fnb.orders o WHERE o.tenant_id = t.tenant_id AND o.table_id = t.id AND o.status = 'open') AS open_order_id`

const ListTables = `SELECT ` + tableCols + ` FROM fnb.tables t
 WHERE t.tenant_id = app.current_tenant_id() AND t.location_id = ? AND (?::text IS NULL OR t.status = ?)
 ORDER BY t.code`

const GetTable = `SELECT ` + tableCols + ` FROM fnb.tables t WHERE t.tenant_id = app.current_tenant_id() AND t.id = ?`

const InsertTable = `INSERT INTO fnb.tables (tenant_id, location_id, area_id, code, capacity, pos_x, pos_y)
VALUES (app.current_tenant_id(), ?, ?, ?, COALESCE(NULLIF(?, 0), 4), ?, ?) RETURNING id`

// Manual status changes; occupied is only set by opening a tab.
const SetTableStatus = `UPDATE fnb.tables SET status = ?
 WHERE tenant_id = app.current_tenant_id() AND id = ?
   AND NOT EXISTS (SELECT 1 FROM fnb.orders o WHERE o.tenant_id = fnb.tables.tenant_id AND o.table_id = fnb.tables.id AND o.status = 'open')
RETURNING id`

const stationCols = `id, location_id, code::text AS code, name, category_ids::text[] AS category_ids, is_default`

const ListStations = `SELECT ` + stationCols + ` FROM fnb.kitchen_stations
 WHERE tenant_id = app.current_tenant_id() AND location_id = ? AND status = 'active' ORDER BY code`

const InsertStation = `INSERT INTO fnb.kitchen_stations (tenant_id, location_id, code, name, category_ids, is_default)
VALUES (app.current_tenant_id(), ?, ?, ?, ?::uuid[], ?) RETURNING ` + stationCols

// ------------------------------------------------------------------ orders --

const orderCols = `id, location_id, terminal_id, table_id, order_type, covers, server_membership_id, customer_id,
       status, opened_at, closed_at, sale_id, notes`

const ListOrders = `SELECT ` + orderCols + ` FROM fnb.orders
 WHERE tenant_id = app.current_tenant_id() AND location_id = ? AND status = COALESCE(?, 'open')
 ORDER BY opened_at DESC LIMIT ? OFFSET ?`

const GetOrder = `SELECT ` + orderCols + ` FROM fnb.orders WHERE tenant_id = app.current_tenant_id() AND id = ?`

const OrderItems = `
SELECT i.id, i.line_no, i.variant_id, v.sku::text AS sku, COALESCE(v.name, p.name) AS name, i.qty, i.modifiers,
       i.notes, i.course, i.station_id, i.fire_status, i.fired_at, i.void_reason
  FROM fnb.order_items i
  JOIN catalog.product_variants v ON v.tenant_id = i.tenant_id AND v.id = i.variant_id
  JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
 WHERE i.tenant_id = app.current_tenant_id() AND i.order_id = ? ORDER BY i.line_no`

const ItemOrder = `SELECT order_id AS id FROM fnb.order_items WHERE tenant_id = app.current_tenant_id() AND id = ?`

const OpenOrder = `SELECT id FROM fnb.open_order(?::jsonb)`
const AddItems = `SELECT count(*) AS n FROM fnb.add_items(?, ?::jsonb)`
const Fire = `SELECT count(*) AS n FROM fnb.fire(?, ?::smallint)`
const VoidItem = `SELECT id FROM fnb.void_item(?, ?)`
const CancelOrder = `SELECT id FROM fnb.cancel_order(?, ?)`
const CloseOrder = `SELECT fnb.close_order(?, ?::jsonb)::text AS result`

// ----------------------------------------------------------------- kitchen --

const ListTickets = `
SELECT k.id, k.order_id, k.station_id, k.ticket_no, k.course, k.status, t.code::text AS table_code, k.created_at, k.ready_at,
       (SELECT COALESCE(jsonb_agg(jsonb_build_object('item_id', i.id, 'name', COALESCE(v.name, p.name), 'qty', ti.qty,
                 'modifiers', i.modifiers, 'notes', i.notes, 'status', i.fire_status) ORDER BY i.line_no), '[]')
          FROM fnb.kitchen_ticket_items ti
          JOIN fnb.order_items i ON i.tenant_id = ti.tenant_id AND i.id = ti.order_item_id
          JOIN catalog.product_variants v ON v.tenant_id = i.tenant_id AND v.id = i.variant_id
          JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
         WHERE ti.tenant_id = k.tenant_id AND ti.ticket_id = k.id) AS items
  FROM fnb.kitchen_tickets k
  JOIN fnb.orders o ON o.tenant_id = k.tenant_id AND o.id = k.order_id
  LEFT JOIN fnb.tables t ON t.tenant_id = o.tenant_id AND t.id = o.table_id
 WHERE k.tenant_id = app.current_tenant_id() AND k.station_id = ?
   AND (CASE WHEN ?::text IS NULL THEN k.status <> 'bumped' ELSE k.status = ? END)
 ORDER BY k.created_at`

const TicketStatus = `SELECT id FROM fnb.set_ticket_status(?, ?)`

// ------------------------------------------------------------ reservations --

const reservationCols = `id, location_id, table_id, customer_id, guest_name, phone, party_size, reserved_for,
       duration_minutes, ends_at, status, order_id, notes, version`

const ListReservations = `SELECT ` + reservationCols + ` FROM fnb.reservations
 WHERE tenant_id = app.current_tenant_id() AND location_id = ?
   AND reserved_for >= COALESCE(?::date, current_date)::timestamp AT TIME ZONE
         (SELECT timezone FROM org.locations WHERE tenant_id = app.current_tenant_id() AND id = ?)
   AND reserved_for <  (COALESCE(?::date, current_date) + 1)::timestamp AT TIME ZONE
         (SELECT timezone FROM org.locations WHERE tenant_id = app.current_tenant_id() AND id = ?)
 ORDER BY reserved_for`

const InsertReservation = `
INSERT INTO fnb.reservations (tenant_id, location_id, table_id, customer_id, guest_name, phone, party_size, reserved_for,
                              duration_minutes, notes)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?, COALESCE(?, 90), ?) RETURNING ` + reservationCols

const SetReservationStatus = `UPDATE fnb.reservations SET status = ?
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ? AND status = 'booked' RETURNING ` + reservationCols

const ReservationExists = `SELECT EXISTS (SELECT 1 FROM fnb.reservations WHERE tenant_id = app.current_tenant_id() AND id = ?)`

const Seat = `SELECT id FROM fnb.seat_reservation(?, ?, ?)`
