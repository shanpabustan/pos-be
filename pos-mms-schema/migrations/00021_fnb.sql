-- +goose Up
-- =============================================================================
-- 00021 F&B MODULE (optional; enable platform module 'fnb')
-- Floor (areas, tables), kitchen stations, open tabs (orders + items),
-- kitchen tickets routed by product category, table reservations.
-- Stock is RESERVED while a tab is open and CONSUMED at payment: closing a
-- tab turns it into a normal sales.post_sale (tax, fiscal, loyalty, outbox).
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS fnb;
GRANT USAGE ON SCHEMA fnb TO app_user, app_readonly, app_platform;

CREATE TABLE fnb.dining_areas (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  location_id  uuid         NOT NULL,
  code         citext       NOT NULL,
  name         text         NOT NULL,
  sort_order   integer      NOT NULL DEFAULT 0,
  status       text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  change_seq   bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, location_id, code),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
SELECT app.register_table('fnb.dining_areas');
SELECT app.enable_location_scope('fnb.dining_areas', 'location_id');

CREATE TABLE fnb.tables (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  location_id  uuid         NOT NULL,
  area_id      uuid,
  code         citext       NOT NULL,                        -- "T12"
  capacity     integer      NOT NULL DEFAULT 4 CHECK (capacity > 0),
  status       text         NOT NULL DEFAULT 'available'
               CHECK (status IN ('available','occupied','reserved','cleaning','out_of_service')),
  pos_x        integer,
  pos_y        integer,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  change_seq   bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, location_id, code),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, area_id)     REFERENCES fnb.dining_areas (tenant_id, id)
);
SELECT app.register_table('fnb.tables');
SELECT app.enable_location_scope('fnb.tables', 'location_id');

-- A station receives items whose product category is (under) one of its
-- categories; the default station takes everything else.
CREATE TABLE fnb.kitchen_stations (
  tenant_id     uuid         NOT NULL,
  id            uuid         NOT NULL DEFAULT uuidv7(),
  location_id   uuid         NOT NULL,
  code          citext       NOT NULL,                       -- KITCHEN, BAR, GRILL
  name          text         NOT NULL,
  category_ids  uuid[]       NOT NULL DEFAULT '{}',
  is_default    boolean      NOT NULL DEFAULT false,
  status        text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  change_seq    bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, location_id, code),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
CREATE UNIQUE INDEX uq_station_default ON fnb.kitchen_stations (tenant_id, location_id) WHERE is_default;
SELECT app.register_table('fnb.kitchen_stations');
SELECT app.enable_location_scope('fnb.kitchen_stations', 'location_id');

-- ------------------------------------------------------------------ orders --
CREATE TABLE fnb.orders (
  tenant_id             uuid         NOT NULL,
  id                    uuid         NOT NULL DEFAULT uuidv7(),
  location_id           uuid         NOT NULL,
  terminal_id           uuid,
  table_id              uuid,
  order_type            text         NOT NULL DEFAULT 'dine_in' CHECK (order_type IN ('dine_in','takeout','delivery')),
  covers                integer      NOT NULL DEFAULT 1 CHECK (covers > 0),
  server_membership_id  uuid,
  customer_id           uuid,
  status                text         NOT NULL DEFAULT 'open' CHECK (status IN ('open','paid','cancelled')),
  opened_at             timestamptz  NOT NULL DEFAULT now(),
  closed_at             timestamptz,
  sale_id               uuid,
  sale_business_date    date,
  cancel_reason         text,
  notes                 text,
  created_at            timestamptz  NOT NULL DEFAULT now(),
  updated_at            timestamptz  NOT NULL DEFAULT now(),
  created_by            uuid         DEFAULT app.current_user_id(),
  updated_by            uuid,
  version               integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id),
  FOREIGN KEY (tenant_id, table_id)    REFERENCES fnb.tables (tenant_id, id),
  FOREIGN KEY (tenant_id, server_membership_id) REFERENCES iam.tenant_memberships (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES crm.customers (tenant_id, id),
  FOREIGN KEY (tenant_id, sale_business_date, sale_id) REFERENCES sales.sales (tenant_id, business_date, id),
  CHECK (order_type <> 'dine_in' OR table_id IS NOT NULL)
);
CREATE UNIQUE INDEX uq_fnb_open_table ON fnb.orders (tenant_id, table_id) WHERE status = 'open';
CREATE INDEX ix_fnb_orders_open ON fnb.orders (tenant_id, location_id, status);
SELECT app.register_table('fnb.orders');
SELECT app.enable_location_scope('fnb.orders', 'location_id');

CREATE TABLE fnb.order_items (
  tenant_id       uuid           NOT NULL,
  id              uuid           NOT NULL DEFAULT uuidv7(),
  order_id        uuid           NOT NULL,
  line_no         integer        NOT NULL,
  variant_id      uuid           NOT NULL,
  qty             numeric(18,4)  NOT NULL CHECK (qty > 0),
  modifiers       jsonb          NOT NULL DEFAULT '[]',     -- [{"modifier_option_id": "...", "qty": 1}] (post_sale shape)
  notes           text,
  course          smallint       NOT NULL DEFAULT 1 CHECK (course BETWEEN 1 AND 9),
  station_id      uuid,
  fire_status     text           NOT NULL DEFAULT 'pending'
                  CHECK (fire_status IN ('pending','fired','ready','served','voided')),
  reservation_id  uuid,                                       -- inventory.stock_reservations
  fired_at        timestamptz,
  void_reason     text,
  created_at      timestamptz    NOT NULL DEFAULT now(),
  updated_at      timestamptz    NOT NULL DEFAULT now(),
  created_by      uuid           DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, order_id, line_no),
  FOREIGN KEY (tenant_id, order_id)       REFERENCES fnb.orders (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id)     REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, station_id)     REFERENCES fnb.kitchen_stations (tenant_id, id),
  FOREIGN KEY (tenant_id, reservation_id) REFERENCES inventory.stock_reservations (tenant_id, id)
);
SELECT app.register_table('fnb.order_items');

CREATE TABLE fnb.kitchen_tickets (
  tenant_id    uuid         NOT NULL,
  id           uuid         NOT NULL DEFAULT uuidv7(),
  order_id     uuid         NOT NULL,
  station_id   uuid         NOT NULL,
  location_id  uuid         NOT NULL,
  ticket_no    integer      NOT NULL,                        -- per location per day
  course       smallint,
  status       text         NOT NULL DEFAULT 'new' CHECK (status IN ('new','in_progress','ready','bumped')),
  ready_at     timestamptz,
  bumped_at    timestamptz,
  created_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, order_id)    REFERENCES fnb.orders (tenant_id, id),
  FOREIGN KEY (tenant_id, station_id)  REFERENCES fnb.kitchen_stations (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
CREATE INDEX ix_tickets_station ON fnb.kitchen_tickets (tenant_id, station_id, status);
SELECT app.register_table('fnb.kitchen_tickets');
SELECT app.enable_location_scope('fnb.kitchen_tickets', 'location_id');

CREATE TABLE fnb.kitchen_ticket_items (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  ticket_id      uuid           NOT NULL,
  order_item_id  uuid           NOT NULL,
  qty            numeric(18,4)  NOT NULL,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, ticket_id)     REFERENCES fnb.kitchen_tickets (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, order_item_id) REFERENCES fnb.order_items (tenant_id, id)
);
SELECT app.register_table('fnb.kitchen_ticket_items');

-- ------------------------------------------------------------ reservations --
CREATE TABLE fnb.reservations (
  tenant_id         uuid         NOT NULL,
  id                uuid         NOT NULL DEFAULT uuidv7(),
  location_id       uuid         NOT NULL,
  table_id          uuid,
  customer_id       uuid,
  guest_name        text         NOT NULL,
  phone             text,
  party_size        integer      NOT NULL CHECK (party_size > 0),
  reserved_for      timestamptz  NOT NULL,
  duration_minutes  integer      NOT NULL DEFAULT 90 CHECK (duration_minutes BETWEEN 15 AND 600),
  ends_at           timestamptz  NOT NULL,                     -- set by trigger
  status            text         NOT NULL DEFAULT 'booked'
                    CHECK (status IN ('booked','seated','completed','cancelled','no_show')),
  order_id          uuid,
  notes             text,
  created_at        timestamptz  NOT NULL DEFAULT now(),
  updated_at        timestamptz  NOT NULL DEFAULT now(),
  created_by        uuid         DEFAULT app.current_user_id(),
  updated_by        uuid,
  version           integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id),
  FOREIGN KEY (tenant_id, table_id)    REFERENCES fnb.tables (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES crm.customers (tenant_id, id),
  FOREIGN KEY (tenant_id, order_id)    REFERENCES fnb.orders (tenant_id, id),
  -- a table cannot be double-booked
  EXCLUDE USING gist (tenant_id WITH =, table_id WITH =, tstzrange(reserved_for, ends_at) WITH &&)
    WHERE (status IN ('booked','seated') AND table_id IS NOT NULL)
);
-- +goose StatementBegin
CREATE FUNCTION fnb.tg_reservation_end() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.ends_at := NEW.reserved_for + make_interval(mins => NEW.duration_minutes);
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_end BEFORE INSERT OR UPDATE OF reserved_for, duration_minutes ON fnb.reservations
  FOR EACH ROW EXECUTE FUNCTION fnb.tg_reservation_end();
CREATE INDEX ix_reservations_time ON fnb.reservations (tenant_id, location_id, reserved_for);
SELECT app.register_table('fnb.reservations');
SELECT app.enable_location_scope('fnb.reservations', 'location_id');

-- --------------------------------------------------------------- functions --
-- +goose StatementBegin
-- { "location_id", "table_id", "order_type", "covers", "terminal_id",
--   "server_membership_id", "customer_id", "notes" }
CREATE FUNCTION fnb.open_order(p jsonb) RETURNS fnb.orders LANGUAGE plpgsql AS $$
DECLARE o fnb.orders%ROWTYPE; t fnb.tables%ROWTYPE;
BEGIN
  IF p ? 'table_id' THEN
    SELECT * INTO t FROM fnb.tables WHERE tenant_id = app.current_tenant_id() AND id = (p ->> 'table_id')::uuid FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'table not found'; END IF;
    IF t.status NOT IN ('available','reserved') THEN RAISE EXCEPTION 'table % is %', t.code, t.status; END IF;
  END IF;
  INSERT INTO fnb.orders (tenant_id, location_id, terminal_id, table_id, order_type, covers, server_membership_id,
                          customer_id, notes)
  VALUES (app.current_tenant_id(), COALESCE(t.location_id, (p ->> 'location_id')::uuid), (p ->> 'terminal_id')::uuid,
          t.id, COALESCE(p ->> 'order_type', CASE WHEN t.id IS NULL THEN 'takeout' ELSE 'dine_in' END),
          COALESCE((p ->> 'covers')::int, 1), (p ->> 'server_membership_id')::uuid, (p ->> 'customer_id')::uuid, p ->> 'notes')
  RETURNING * INTO o;
  IF t.id IS NOT NULL THEN
    UPDATE fnb.tables SET status = 'occupied' WHERE tenant_id = t.tenant_id AND id = t.id;
  END IF;
  RETURN o;
END $$;

-- Station for a variant at a location: deepest station category containing
-- the product's category, else the default station.
CREATE FUNCTION fnb.station_for(p_location_id uuid, p_variant_id uuid) RETURNS uuid LANGUAGE sql STABLE AS $$
  SELECT COALESCE(
    (SELECT s.id
       FROM catalog.product_variants v
       JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
       JOIN catalog.categories pc ON pc.tenant_id = p.tenant_id AND pc.id = p.category_id
       JOIN fnb.kitchen_stations s ON s.tenant_id = v.tenant_id AND s.location_id = p_location_id AND s.status = 'active'
       JOIN catalog.categories sc ON sc.tenant_id = s.tenant_id AND sc.id = ANY (s.category_ids)
      WHERE v.tenant_id = app.current_tenant_id() AND v.id = p_variant_id AND pc.path <@ sc.path
      ORDER BY sc.depth DESC LIMIT 1),
    (SELECT id FROM fnb.kitchen_stations
      WHERE tenant_id = app.current_tenant_id() AND location_id = p_location_id AND is_default AND status = 'active'))
$$;

-- p_items: [{"variant_id", "qty", "modifiers": [...], "notes", "course"}]
-- Stocked items are reserved for the tab.
CREATE FUNCTION fnb.add_items(p_order_id uuid, p_items jsonb) RETURNS SETOF fnb.order_items LANGUAGE plpgsql AS $$
DECLARE o fnb.orders%ROWTYPE; it jsonb; v_line integer; v_mode text; v_res uuid; r fnb.order_items%ROWTYPE;
BEGIN
  SELECT * INTO o FROM fnb.orders WHERE tenant_id = app.current_tenant_id() AND id = p_order_id FOR UPDATE;
  IF NOT FOUND OR o.status <> 'open' THEN RAISE EXCEPTION 'order is not open'; END IF;
  SELECT COALESCE(max(line_no), 0) INTO v_line FROM fnb.order_items WHERE tenant_id = o.tenant_id AND order_id = o.id;
  FOR it IN SELECT * FROM jsonb_array_elements(p_items) LOOP
    v_line := v_line + 1;
    SELECT p.inventory_mode INTO v_mode FROM catalog.product_variants v
      JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
     WHERE v.tenant_id = o.tenant_id AND v.id = (it ->> 'variant_id')::uuid;
    IF NOT FOUND THEN RAISE EXCEPTION 'variant % not found', it ->> 'variant_id'; END IF;
    v_res := NULL;
    IF v_mode = 'stocked' THEN
      v_res := (inventory.reserve_stock(o.location_id, (it ->> 'variant_id')::uuid, (it ->> 'qty')::numeric,
                                        NULL, 'fnb_order', o.id)).id;
    END IF;
    INSERT INTO fnb.order_items (tenant_id, order_id, line_no, variant_id, qty, modifiers, notes, course, station_id, reservation_id)
    VALUES (o.tenant_id, o.id, v_line, (it ->> 'variant_id')::uuid, (it ->> 'qty')::numeric,
            COALESCE(it -> 'modifiers', '[]'), it ->> 'notes', COALESCE((it ->> 'course')::smallint, 1),
            fnb.station_for(o.location_id, (it ->> 'variant_id')::uuid), v_res)
    RETURNING * INTO r;
    RETURN NEXT r;
  END LOOP;
END $$;

-- Send pending items (optionally one course) to the kitchen: one ticket per station.
CREATE FUNCTION fnb.fire(p_order_id uuid, p_course smallint DEFAULT NULL) RETURNS SETOF fnb.kitchen_tickets LANGUAGE plpgsql AS $$
DECLARE o fnb.orders%ROWTYPE; st record; t fnb.kitchen_tickets%ROWTYPE; v_no integer;
BEGIN
  SELECT * INTO o FROM fnb.orders WHERE tenant_id = app.current_tenant_id() AND id = p_order_id FOR UPDATE;
  IF NOT FOUND OR o.status <> 'open' THEN RAISE EXCEPTION 'order is not open'; END IF;
  FOR st IN SELECT DISTINCT station_id FROM fnb.order_items
             WHERE tenant_id = o.tenant_id AND order_id = o.id AND fire_status = 'pending'
               AND (p_course IS NULL OR course = p_course)
  LOOP
    IF st.station_id IS NULL THEN
      RAISE EXCEPTION 'no kitchen station for some items; create a default station for this location';
    END IF;
    SELECT COALESCE(max(ticket_no), 0) + 1 INTO v_no FROM fnb.kitchen_tickets
     WHERE tenant_id = o.tenant_id AND location_id = o.location_id
       AND created_at >= (org.location_business_date(o.location_id)::timestamp AT TIME ZONE
                          (SELECT timezone FROM org.locations WHERE tenant_id = o.tenant_id AND id = o.location_id));
    INSERT INTO fnb.kitchen_tickets (tenant_id, order_id, station_id, location_id, ticket_no, course)
    VALUES (o.tenant_id, o.id, st.station_id, o.location_id, v_no, p_course) RETURNING * INTO t;
    INSERT INTO fnb.kitchen_ticket_items (tenant_id, ticket_id, order_item_id, qty)
    SELECT o.tenant_id, t.id, id, qty FROM fnb.order_items
     WHERE tenant_id = o.tenant_id AND order_id = o.id AND fire_status = 'pending' AND station_id = st.station_id
       AND (p_course IS NULL OR course = p_course);
    UPDATE fnb.order_items SET fire_status = 'fired', fired_at = now()
     WHERE tenant_id = o.tenant_id AND order_id = o.id AND fire_status = 'pending' AND station_id = st.station_id
       AND (p_course IS NULL OR course = p_course);
    PERFORM app.emit_event('kitchen_ticket', t.id, 'fnb.ticket_fired',
                           jsonb_build_object('ticket_id', t.id, 'station_id', t.station_id, 'location_id', t.location_id,
                                              'ticket_no', t.ticket_no, 'order_id', o.id));
    RETURN NEXT t;
  END LOOP;
END $$;

-- Kitchen display: in_progress -> ready (items ready) -> bumped (items served).
CREATE FUNCTION fnb.set_ticket_status(p_ticket_id uuid, p_status text) RETURNS fnb.kitchen_tickets LANGUAGE plpgsql AS $$
DECLARE t fnb.kitchen_tickets%ROWTYPE;
BEGIN
  IF p_status NOT IN ('in_progress','ready','bumped') THEN RAISE EXCEPTION 'invalid ticket status %', p_status; END IF;
  UPDATE fnb.kitchen_tickets
     SET status = p_status,
         ready_at = CASE WHEN p_status = 'ready' THEN now() ELSE ready_at END,
         bumped_at = CASE WHEN p_status = 'bumped' THEN now() ELSE bumped_at END
   WHERE tenant_id = app.current_tenant_id() AND id = p_ticket_id AND status <> 'bumped'
  RETURNING * INTO t;
  IF NOT FOUND THEN RAISE EXCEPTION 'ticket not found or already bumped'; END IF;
  IF p_status IN ('ready','bumped') THEN
    UPDATE fnb.order_items i SET fire_status = CASE p_status WHEN 'ready' THEN 'ready' ELSE 'served' END
      FROM fnb.kitchen_ticket_items ti
     WHERE ti.tenant_id = t.tenant_id AND ti.ticket_id = t.id AND i.tenant_id = ti.tenant_id
       AND i.id = ti.order_item_id AND i.fire_status <> 'voided';
  END IF;
  RETURN t;
END $$;

CREATE FUNCTION fnb.void_item(p_item_id uuid, p_reason text) RETURNS fnb.order_items LANGUAGE plpgsql AS $$
DECLARE i fnb.order_items%ROWTYPE;
BEGIN
  IF COALESCE(trim(p_reason), '') = '' THEN RAISE EXCEPTION 'a void reason is required'; END IF;
  SELECT i2.* INTO i FROM fnb.order_items i2 JOIN fnb.orders o ON o.tenant_id = i2.tenant_id AND o.id = i2.order_id
   WHERE i2.tenant_id = app.current_tenant_id() AND i2.id = p_item_id AND o.status = 'open' FOR UPDATE OF i2;
  IF NOT FOUND THEN RAISE EXCEPTION 'item not found on an open order'; END IF;
  IF i.fire_status = 'voided' THEN RAISE EXCEPTION 'item already voided'; END IF;
  IF i.reservation_id IS NOT NULL THEN PERFORM inventory.release_reservation(i.reservation_id, 'released'); END IF;
  UPDATE fnb.order_items SET fire_status = 'voided', void_reason = p_reason
   WHERE tenant_id = i.tenant_id AND id = i.id RETURNING * INTO i;
  IF i.fired_at IS NOT NULL THEN
    PERFORM app.emit_event('order_item', i.id, 'fnb.item_voided',
                           jsonb_build_object('order_id', i.order_id, 'item_id', i.id, 'station_id', i.station_id, 'reason', p_reason));
  END IF;
  RETURN i;
END $$;

-- Pay the tab: build a POS sale from the non-void items, release the tab's
-- reservations (the sale consumes the stock), link the sale, free the table.
-- p: { "client_txn_id"*, "terminal_id", "payments"*, "customer_id", "line_discounts": {"<item_id>": [...]} }
CREATE FUNCTION fnb.close_order(p_order_id uuid, p jsonb) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE o fnb.orders%ROWTYPE; i record; v_lines jsonb := '[]'; r jsonb;
BEGIN
  SELECT * INTO o FROM fnb.orders WHERE tenant_id = app.current_tenant_id() AND id = p_order_id FOR UPDATE;
  IF NOT FOUND OR o.status <> 'open' THEN RAISE EXCEPTION 'order is not open'; END IF;
  FOR i IN SELECT * FROM fnb.order_items WHERE tenant_id = o.tenant_id AND order_id = o.id AND fire_status <> 'voided' ORDER BY line_no LOOP
    v_lines := v_lines || jsonb_strip_nulls(jsonb_build_object('id', i.id, 'variant_id', i.variant_id, 'qty', i.qty,
                 'modifiers', i.modifiers, 'discounts', p -> 'line_discounts' -> i.id::text));
    IF i.reservation_id IS NOT NULL THEN PERFORM inventory.release_reservation(i.reservation_id, 'consumed'); END IF;
  END LOOP;
  IF jsonb_array_length(v_lines) = 0 THEN RAISE EXCEPTION 'nothing to bill: all items are voided'; END IF;

  r := sales.post_sale(jsonb_strip_nulls(jsonb_build_object(
         'client_txn_id', p ->> 'client_txn_id', 'terminal_id', COALESCE(p ->> 'terminal_id', o.terminal_id::text),
         'location_id', o.location_id, 'cashier_membership_id', COALESCE(p ->> 'cashier_membership_id', o.server_membership_id::text),
         'customer_id', COALESCE(p ->> 'customer_id', o.customer_id::text), 'channel', 'pos',
         'lines', v_lines, 'payments', p -> 'payments',
         'notes', 'F&B order ' || o.id::text)));

  UPDATE fnb.orders SET status = 'paid', closed_at = now(), sale_id = (r ->> 'sale_id')::uuid,
         sale_business_date = (r ->> 'business_date')::date
   WHERE tenant_id = o.tenant_id AND id = o.id;
  IF o.table_id IS NOT NULL THEN
    UPDATE fnb.tables SET status = 'cleaning' WHERE tenant_id = o.tenant_id AND id = o.table_id;
  END IF;
  UPDATE fnb.reservations SET status = 'completed' WHERE tenant_id = o.tenant_id AND order_id = o.id AND status = 'seated';
  RETURN r || jsonb_build_object('order_id', o.id);
END $$;

CREATE FUNCTION fnb.cancel_order(p_order_id uuid, p_reason text) RETURNS fnb.orders LANGUAGE plpgsql AS $$
DECLARE o fnb.orders%ROWTYPE; v_res uuid;
BEGIN
  IF COALESCE(trim(p_reason), '') = '' THEN RAISE EXCEPTION 'a cancel reason is required'; END IF;
  SELECT * INTO o FROM fnb.orders WHERE tenant_id = app.current_tenant_id() AND id = p_order_id FOR UPDATE;
  IF NOT FOUND OR o.status <> 'open' THEN RAISE EXCEPTION 'order is not open'; END IF;
  FOR v_res IN SELECT reservation_id FROM fnb.order_items
                WHERE tenant_id = o.tenant_id AND order_id = o.id AND reservation_id IS NOT NULL AND fire_status <> 'voided' LOOP
    PERFORM inventory.release_reservation(v_res, 'released');
  END LOOP;
  UPDATE fnb.order_items SET fire_status = 'voided', void_reason = p_reason
   WHERE tenant_id = o.tenant_id AND order_id = o.id AND fire_status <> 'voided';
  UPDATE fnb.orders SET status = 'cancelled', closed_at = now(), cancel_reason = p_reason
   WHERE tenant_id = o.tenant_id AND id = o.id RETURNING * INTO o;
  IF o.table_id IS NOT NULL THEN
    UPDATE fnb.tables SET status = 'available' WHERE tenant_id = o.tenant_id AND id = o.table_id;
  END IF;
  RETURN o;
END $$;

-- Seat a booked party: opens the order on the reserved table.
CREATE FUNCTION fnb.seat_reservation(p_reservation_id uuid, p_terminal_id uuid DEFAULT NULL, p_server uuid DEFAULT NULL)
RETURNS fnb.orders LANGUAGE plpgsql AS $$
DECLARE r fnb.reservations%ROWTYPE; o fnb.orders%ROWTYPE;
BEGIN
  SELECT * INTO r FROM fnb.reservations WHERE tenant_id = app.current_tenant_id() AND id = p_reservation_id FOR UPDATE;
  IF NOT FOUND OR r.status <> 'booked' THEN RAISE EXCEPTION 'reservation is not booked'; END IF;
  IF r.table_id IS NULL THEN RAISE EXCEPTION 'assign a table before seating'; END IF;
  o := fnb.open_order(jsonb_strip_nulls(jsonb_build_object('table_id', r.table_id, 'covers', r.party_size,
         'customer_id', r.customer_id, 'terminal_id', p_terminal_id, 'server_membership_id', p_server,
         'notes', 'reservation ' || r.guest_name)));
  UPDATE fnb.reservations SET status = 'seated', order_id = o.id WHERE tenant_id = r.tenant_id AND id = r.id;
  RETURN o;
END $$;
-- +goose StatementEnd

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('fnb.serve',   'fnb', 'Open tabs, add / fire / void items, take payment'),
  ('fnb.kitchen', 'fnb', 'Work the kitchen display (ticket status)'),
  ('fnb.manage',  'fnb', 'Manage dining areas, tables, stations and reservations');

-- +goose Down
DELETE FROM iam.permissions WHERE code IN ('fnb.serve','fnb.kitchen','fnb.manage');
DROP FUNCTION IF EXISTS fnb.seat_reservation(uuid, uuid, uuid), fnb.cancel_order(uuid, text), fnb.close_order(uuid, jsonb),
  fnb.void_item(uuid, text), fnb.set_ticket_status(uuid, text), fnb.fire(uuid, smallint),
  fnb.add_items(uuid, jsonb), fnb.station_for(uuid, uuid), fnb.open_order(jsonb);
DROP TABLE IF EXISTS fnb.reservations, fnb.kitchen_ticket_items, fnb.kitchen_tickets, fnb.order_items, fnb.orders,
  fnb.kitchen_stations, fnb.tables, fnb.dining_areas CASCADE;
DROP FUNCTION IF EXISTS fnb.tg_reservation_end();
DROP SCHEMA IF EXISTS fnb CASCADE;
