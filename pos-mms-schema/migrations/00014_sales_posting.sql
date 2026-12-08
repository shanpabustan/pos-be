-- +goose Up
-- =============================================================================
-- 00014 SALES POSTING
--   integration.outbox_events (minimal; relay tables in Phase 5)
--   inventory.consume_variant  stock / bundle / recipe / modifier expansion
--   sales.post_sale(payload)   the single entry point, online and offline
--   sales.void_sale, sales.post_return, sales.sync_batch
--   sales.generate_reading     X (per cash session) and Z (per terminal-day)
-- Extension hooks (stored value, loyalty) are no-op stubs replaced in 00017.
-- =============================================================================

CREATE SCHEMA IF NOT EXISTS integration;
GRANT USAGE ON SCHEMA integration TO app_user, app_readonly, app_platform;

-- Transactional outbox: written in the same transaction as the business
-- change; a relay (Phase 5) publishes rows WHERE published_at IS NULL.
CREATE TABLE integration.outbox_events (
  tenant_id       uuid         NOT NULL,
  created_at      timestamptz  NOT NULL DEFAULT now(),
  id              uuid         NOT NULL DEFAULT uuidv7(),
  aggregate_type  text         NOT NULL,
  aggregate_id    uuid         NOT NULL,
  event_type      text         NOT NULL CHECK (event_type ~ '^[a-z_]+\.[a-z_]+$'),
  payload         jsonb        NOT NULL DEFAULT '{}',
  published_at    timestamptz,
  attempts        integer      NOT NULL DEFAULT 0,
  last_error      text,
  PRIMARY KEY (tenant_id, created_at, id)
) PARTITION BY RANGE (created_at);
CREATE INDEX ix_outbox_unpublished ON integration.outbox_events (created_at, id) WHERE published_at IS NULL;
CREATE INDEX ix_outbox_aggregate ON integration.outbox_events (tenant_id, aggregate_type, aggregate_id);
SELECT app.register_table('integration.outbox_events');
REVOKE DELETE ON integration.outbox_events FROM app_user;
SELECT app.ensure_monthly_partitions('integration.outbox_events', 3, 1);

-- +goose StatementBegin
CREATE FUNCTION app.emit_event(p_aggregate_type text, p_aggregate_id uuid, p_event_type text, p_payload jsonb)
RETURNS void LANGUAGE sql AS $$
  INSERT INTO integration.outbox_events (tenant_id, aggregate_type, aggregate_id, event_type, payload)
  VALUES (app.current_tenant_id(), p_aggregate_type, p_aggregate_id, p_event_type, COALESCE(p_payload, '{}'))
$$;

-- Hooks replaced by Phase 4 (00017). Defaults: stored value unsupported,
-- loyalty does nothing.
CREATE FUNCTION sales.hook_capture_stored_value(p_sale_id uuid, p_business_date date, p_payment_id uuid,
                                                p_kind text, p_amount numeric, p_payment jsonb)
RETURNS uuid LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'tender kind % is not available yet', p_kind;
END $$;
CREATE FUNCTION sales.hook_after_sale(p_event text, p_sale_id uuid, p_business_date date, p_doc_id uuid)
RETURNS void LANGUAGE sql AS $$ SELECT NULL::void $$;

-- -------------------------------------------------------- stock expansion --
-- Consume p_qty (in the variant's base UoM) of a sold variant, expanding by
-- inventory_mode. Returns the cost of what was consumed (positive).
--   stocked    -> outbound movement (FEFO for lots unless a lot is given)
--   components -> each bundle component, recursively
--   recipe     -> the active recipe's components x qty / yield x (1 + waste)
--   none       -> nothing
CREATE FUNCTION inventory.consume_variant(
  p_location_id uuid, p_variant_id uuid, p_qty numeric, p_movement_type text,
  p_source_doc_type text, p_source_doc_id uuid, p_source_line_id uuid,
  p_business_date date, p_occurred_at timestamptz,
  p_lot_id uuid DEFAULT NULL, p_serial_id uuid DEFAULT NULL, p_depth integer DEFAULT 0)
RETURNS numeric LANGUAGE plpgsql AS $$
DECLARE
  v_mode text; v_cost numeric := 0; m inventory.stock_movements%ROWTYPE; c record;
  v_recipe catalog.recipes%ROWTYPE;
BEGIN
  IF p_depth > 5 THEN RAISE EXCEPTION 'bundle/recipe nesting too deep for variant %', p_variant_id; END IF;
  IF p_qty IS NULL OR p_qty <= 0 THEN RETURN 0; END IF;
  SELECT p.inventory_mode INTO v_mode
    FROM catalog.product_variants v JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
   WHERE v.tenant_id = app.current_tenant_id() AND v.id = p_variant_id;

  IF v_mode = 'stocked' THEN
    IF p_lot_id IS NOT NULL OR p_serial_id IS NOT NULL THEN
      m := inventory.post_movement(
        p_location_id => p_location_id, p_variant_id => p_variant_id, p_qty => -p_qty,
        p_movement_type => p_movement_type, p_lot_id => p_lot_id, p_serial_id => p_serial_id,
        p_source_doc_type => p_source_doc_type, p_source_doc_id => p_source_doc_id,
        p_source_line_id => p_source_line_id, p_business_date => p_business_date, p_occurred_at => p_occurred_at);
      v_cost := -m.total_cost;
    ELSE
      SELECT COALESCE(-sum(total_cost), 0) INTO v_cost FROM inventory.post_movement_fefo(
        p_location_id, p_variant_id, -p_qty, p_movement_type, p_source_doc_type, p_source_doc_id,
        p_source_line_id, NULL, p_business_date, p_occurred_at);
    END IF;

  ELSIF v_mode = 'components' THEN
    FOR c IN SELECT bc.component_variant_id, bc.qty, bc.uom_id, cv.product_id, cp.base_uom_id
               FROM catalog.bundle_components bc
               JOIN catalog.product_variants cv ON cv.tenant_id = bc.tenant_id AND cv.id = bc.component_variant_id
               JOIN catalog.products cp ON cp.tenant_id = cv.tenant_id AND cp.id = cv.product_id
              WHERE bc.tenant_id = app.current_tenant_id() AND bc.bundle_variant_id = p_variant_id
    LOOP
      v_cost := v_cost + inventory.consume_variant(
        p_location_id, c.component_variant_id,
        catalog.convert_qty(c.product_id, p_qty * c.qty, c.uom_id, c.base_uom_id),
        p_movement_type, p_source_doc_type, p_source_doc_id, p_source_line_id,
        p_business_date, p_occurred_at, NULL, NULL, p_depth + 1);
    END LOOP;

  ELSIF v_mode = 'recipe' THEN
    SELECT * INTO v_recipe FROM catalog.recipes
     WHERE tenant_id = app.current_tenant_id() AND variant_id = p_variant_id
       AND valid_from <= p_occurred_at AND (valid_to IS NULL OR valid_to > p_occurred_at)
     ORDER BY valid_from DESC LIMIT 1;
    IF NOT FOUND THEN RAISE EXCEPTION 'no active recipe for variant %', p_variant_id; END IF;
    FOR c IN SELECT rc.component_variant_id, rc.qty, rc.uom_id, rc.waste_pct, cv.product_id, cp.base_uom_id
               FROM catalog.recipe_components rc
               JOIN catalog.product_variants cv ON cv.tenant_id = rc.tenant_id AND cv.id = rc.component_variant_id
               JOIN catalog.products cp ON cp.tenant_id = cv.tenant_id AND cp.id = cv.product_id
              WHERE rc.tenant_id = app.current_tenant_id() AND rc.recipe_id = v_recipe.id
    LOOP
      v_cost := v_cost + inventory.consume_variant(
        p_location_id, c.component_variant_id,
        catalog.convert_qty(c.product_id, p_qty / v_recipe.yield_qty * c.qty * (1 + c.waste_pct / 100),
                            c.uom_id, c.base_uom_id),
        'recipe_consumption', p_source_doc_type, p_source_doc_id, p_source_line_id,
        p_business_date, p_occurred_at, NULL, NULL, p_depth + 1);
    END LOOP;
  END IF;
  RETURN round(v_cost, 4);
END $$;

-- ------------------------------------------------------------ line pricing --
-- Prices one line: resolves/validates the price, applies discounts and the
-- tax engine. Returns the computed line as jsonb (inserted by post_sale).
-- Rounding: per line, half-up to the currency's minor units.
CREATE FUNCTION sales.price_line(
  p_line jsonb, p_loc org.locations, p_business_date date, p_at timestamptz, p_channel text,
  p_currency char(3), p_customer_group_id uuid, p_cashier_membership_id uuid, p_is_offline boolean,
  p_parent jsonb DEFAULT NULL)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  v_mu       integer;
  v_variant  uuid := (p_line ->> 'variant_id')::uuid;
  v_option   catalog.modifier_options%ROWTYPE;
  v_prod     catalog.products%ROWTYPE;
  v_name     text; v_sku text;
  v_qty      numeric := (p_line ->> 'qty')::numeric;
  v_uom      uuid := (p_line ->> 'uom_id')::uuid;
  v_qty_base numeric;
  v_price    record;
  v_pl_id    uuid; v_pli_id uuid;
  v_unit     numeric; v_list numeric; v_override uuid; v_mismatch boolean := false; v_incl boolean;
  v_taxcat   uuid;
  v_gross    numeric; v_excl numeric; v_incl_amt numeric;
  v_nc numeric := 0; v_factor numeric := 1; v_fixed numeric := 0;
  r record; d jsonb; dt pricing.discount_types%ROWTYPE; pr pricing.promotions%ROWTYPE; cp pricing.coupons%ROWTYPE;
  v_effect   text := 'none';
  v_disc_excl numeric := 0; v_disc_incl numeric := 0; v_amt numeric; v_basis numeric; v_val numeric;
  v_discounts jsonb := '[]'; v_n_disc integer; v_nonstack boolean := false; v_has_promo boolean := false;
  v_net_incl numeric; v_net_excl numeric; v_net numeric; v_tax numeric := 0; v_total numeric;
  v_detail jsonb := '[]'; v_bucket text; v_run numeric; v_t numeric; v_approver uuid; v_perm text;
  f jsonb;
BEGIN
  SELECT minor_units INTO v_mu FROM ref.currencies WHERE code = p_currency;
  IF v_qty IS NULL OR v_qty <= 0 THEN RAISE EXCEPTION 'line qty must be positive'; END IF;

  -- what is being sold -----------------------------------------------------
  IF p_parent IS NOT NULL THEN                      -- modifier line
    SELECT * INTO v_option FROM catalog.modifier_options
     WHERE tenant_id = p_loc.tenant_id AND id = (p_line ->> 'modifier_option_id')::uuid;
    IF NOT FOUND THEN RAISE EXCEPTION 'modifier option % not found', p_line ->> 'modifier_option_id'; END IF;
    v_variant := v_option.variant_id;
    v_name := v_option.name;
    v_qty := (p_parent ->> 'qty')::numeric * v_qty;  -- modifier qty is per parent unit
  END IF;

  IF v_variant IS NOT NULL THEN
    SELECT p.* INTO v_prod FROM catalog.product_variants v
      JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
     WHERE v.tenant_id = p_loc.tenant_id AND v.id = v_variant;
    IF NOT FOUND THEN RAISE EXCEPTION 'variant % not found', v_variant; END IF;
    SELECT v.sku::text, COALESCE(v.name, v_prod.name || COALESCE(' ' || v.variant_label, ''))
      INTO v_sku, v_name FROM catalog.product_variants v WHERE v.tenant_id = p_loc.tenant_id AND v.id = v_variant;
    IF p_parent IS NOT NULL THEN v_name := v_option.name; END IF;
    v_taxcat := v_prod.tax_category_id;
    v_uom := COALESCE(v_uom, v_prod.base_uom_id);
    v_qty_base := CASE WHEN p_parent IS NOT NULL THEN v_qty * v_option.qty
                       ELSE catalog.convert_qty(v_prod.id, v_qty, v_uom, v_prod.base_uom_id) END;
    IF v_qty_base IS NULL THEN RAISE EXCEPTION 'cannot convert % to the base unit of %', v_uom, v_sku; END IF;
    IF p_parent IS NULL AND NOT p_is_offline THEN
      IF NOT EXISTS (SELECT 1 FROM catalog.effective_variant(p_loc.org_unit_id, v_variant) e
                      WHERE e.is_visible AND e.is_ranged AND e.is_sellable) THEN
        RAISE EXCEPTION 'item % is not sellable at %', v_sku, p_loc.code;
      END IF;
    END IF;
  ELSE
    v_taxcat := (p_parent ->> 'tax_category_id')::uuid;
    v_qty_base := v_qty;
  END IF;

  -- price ------------------------------------------------------------------
  IF p_parent IS NOT NULL THEN
    SELECT mop.price_delta INTO v_list FROM pricing.modifier_option_prices mop
     WHERE mop.tenant_id = p_loc.tenant_id AND mop.modifier_option_id = v_option.id
       AND mop.price_list_id = (p_parent ->> 'price_list_id')::uuid;
    v_list := COALESCE(v_list, v_option.price_delta);
    v_incl := COALESCE((p_parent ->> 'prices_include_tax')::boolean, true);
  ELSE
    SELECT * INTO v_price FROM pricing.resolve_price(p_loc.id, v_variant, v_uom, v_qty, p_channel,
                                                     p_customer_group_id, p_currency, p_at);
    v_list := v_price.unit_price;
    v_pl_id := v_price.price_list_id; v_pli_id := v_price.price_list_item_id;
    v_incl := COALESCE(v_price.prices_include_tax, (p_line ->> 'prices_include_tax')::boolean, true);
  END IF;
  v_unit := COALESCE((p_line ->> 'unit_price')::numeric, v_list);
  IF v_unit IS NULL THEN RAISE EXCEPTION 'no price for % at %', COALESCE(v_sku, v_name), p_loc.code; END IF;
  IF v_list IS DISTINCT FROM v_unit THEN
    IF p_is_offline THEN
      v_mismatch := v_list IS NOT NULL;              -- accept the device price, flag it
    ELSIF p_parent IS NULL AND NOT v_prod.allow_price_override THEN
      RAISE EXCEPTION 'price override is not allowed for %', v_sku USING ERRCODE = 'insufficient_privilege';
    ELSE
      v_override := app.current_user_id();
    END IF;
  END IF;

  -- tax rates ----------------------------------------------------------------
  FOR r IN SELECT * FROM tax.rates_for(p_loc.tax_jurisdiction_id, v_taxcat, p_business_date) LOOP
    IF r.calc_method = 'fixed_per_unit' THEN v_fixed := v_fixed + r.rate * v_qty;
    ELSIF r.is_compound THEN v_factor := v_factor * (1 + r.rate / 100);
    ELSE v_nc := v_nc + r.rate / 100; END IF;
    v_bucket := COALESCE(v_bucket, r.report_bucket);
  END LOOP;
  v_factor := (1 + v_nc) * v_factor;

  v_gross := round(v_unit * v_qty, v_mu);
  IF v_incl THEN v_excl := (v_gross - v_fixed) / v_factor; ELSE v_excl := v_gross; END IF;
  v_incl_amt := v_excl * v_factor + v_fixed;

  -- discounts ------------------------------------------------------------------
  v_n_disc := jsonb_array_length(COALESCE(p_line -> 'discounts', '[]'));
  FOR d IN SELECT * FROM jsonb_array_elements(COALESCE(p_line -> 'discounts', '[]')) LOOP
    dt := NULL; pr := NULL; cp := NULL;
    IF d ? 'coupon_id' THEN
      SELECT * INTO cp FROM pricing.coupons WHERE tenant_id = p_loc.tenant_id AND id = (d ->> 'coupon_id')::uuid;
      IF NOT FOUND OR cp.status <> 'active' OR (cp.valid_from IS NOT NULL AND cp.valid_from > p_at)
         OR (cp.valid_to IS NOT NULL AND cp.valid_to <= p_at) THEN
        RAISE EXCEPTION 'coupon is not valid';
      END IF;
      IF cp.max_uses IS NOT NULL AND (SELECT count(DISTINCT x.sale_id) FROM sales.sale_line_discounts x
                                        JOIN sales.sales s ON s.tenant_id = x.tenant_id AND s.business_date = x.business_date AND s.id = x.sale_id
                                       WHERE x.tenant_id = p_loc.tenant_id AND x.coupon_id = cp.id AND s.status = 'completed') >= cp.max_uses THEN
        RAISE EXCEPTION 'coupon % has been fully redeemed', cp.code;
      END IF;
      d := d || jsonb_build_object('promotion_id', cp.promotion_id);
    END IF;

    IF d ? 'discount_type_id' THEN
      SELECT * INTO dt FROM pricing.discount_types WHERE tenant_id = p_loc.tenant_id AND id = (d ->> 'discount_type_id')::uuid;
      IF NOT FOUND OR dt.status <> 'active' THEN RAISE EXCEPTION 'discount type % not available', d ->> 'discount_type_id'; END IF;
      IF NOT dt.is_stackable THEN v_nonstack := true; END IF;
      -- required capture fields (e.g. SC/PWD id and name)
      FOR f IN SELECT * FROM jsonb_array_elements(dt.capture_fields) LOOP
        IF COALESCE((f ->> 'required')::boolean, false) AND COALESCE(d -> 'captured' ->> (f ->> 'key'), '') = '' THEN
          RAISE EXCEPTION 'discount %: % is required', dt.code, f ->> 'label';
        END IF;
      END LOOP;
      -- approvals
      IF dt.requires_approval OR dt.required_permission IS NOT NULL OR NOT dt.is_statutory THEN
        v_approver := COALESCE((d ->> 'approved_by')::uuid, p_cashier_membership_id);
        v_perm := COALESCE(dt.required_permission, 'sales.discount_manual');
        IF v_approver IS NULL OR NOT iam.has_permission(v_approver, v_perm, p_loc.org_unit_id) THEN
          RAISE EXCEPTION 'discount % requires permission %', dt.code, v_perm USING ERRCODE = 'insufficient_privilege';
        END IF;
      END IF;
      IF dt.tax_effect <> 'none' THEN v_effect := dt.tax_effect; END IF;
      v_basis := CASE dt.base WHEN 'price_excl_tax' THEN v_excl ELSE v_incl_amt END;
      v_val := COALESCE((d ->> 'value')::numeric, dt.default_value);
      v_amt := CASE dt.calc_method
                 WHEN 'percent' THEN v_basis * v_val / 100
                 WHEN 'amount' THEN v_val
                 WHEN 'fixed_price' THEN v_basis - v_val * v_qty END;
      IF dt.max_value IS NOT NULL THEN v_amt := least(v_amt, dt.max_value); END IF;
      v_amt := round(greatest(least(v_amt, v_basis), 0), v_mu);
      IF dt.base = 'price_excl_tax' THEN v_disc_excl := v_disc_excl + v_amt; ELSE v_disc_incl := v_disc_incl + v_amt; END IF;
      v_discounts := v_discounts || jsonb_build_object(
        'discount_type_id', dt.id, 'code', dt.code, 'calc_method', dt.calc_method, 'value', v_val,
        'basis', dt.base, 'tax_effect', dt.tax_effect, 'amount', v_amt, 'approved_by', v_approver,
        'captured', COALESCE(d -> 'captured', '{}'), 'excludes_promotions', dt.excludes_promotions);

    ELSIF d ? 'promotion_id' THEN
      SELECT * INTO pr FROM pricing.promotions WHERE tenant_id = p_loc.tenant_id AND id = (d ->> 'promotion_id')::uuid;
      IF NOT FOUND OR pr.status <> 'active' OR pr.starts_at > p_at OR (pr.ends_at IS NOT NULL AND pr.ends_at <= p_at) THEN
        RAISE EXCEPTION 'promotion is not active';
      END IF;
      IF NOT EXISTS (SELECT 1 FROM pricing.promotion_assignments pa
                       JOIN org.org_units au ON au.tenant_id = pa.tenant_id AND au.id = pa.org_unit_id
                       JOIN org.org_units lu ON lu.tenant_id = pa.tenant_id AND lu.id = p_loc.org_unit_id
                      WHERE pa.tenant_id = p_loc.tenant_id AND pa.promotion_id = pr.id
                        AND au.path @> lu.path AND pa.channel IN (p_channel, 'any')) THEN
        RAISE EXCEPTION 'promotion % does not apply at %', pr.code, p_loc.code;
      END IF;
      IF pr.requires_coupon AND cp.id IS NULL THEN RAISE EXCEPTION 'promotion % requires a coupon', pr.code; END IF;
      IF NOT pr.is_stackable THEN v_nonstack := true; END IF;
      v_has_promo := true;
      -- the POS computes promotion amounts; the server validates and records them
      v_amt := round(greatest(COALESCE((d ->> 'amount')::numeric, 0), 0), v_mu);
      IF v_incl THEN v_disc_incl := v_disc_incl + least(v_amt, v_incl_amt);
      ELSE v_disc_excl := v_disc_excl + least(v_amt, v_excl); END IF;
      v_discounts := v_discounts || jsonb_build_object(
        'promotion_id', pr.id, 'coupon_id', cp.id, 'code', COALESCE(cp.code::text, pr.code::text),
        'calc_method', 'amount', 'value', v_amt, 'basis', CASE WHEN v_incl THEN 'price_incl_tax' ELSE 'price_excl_tax' END,
        'tax_effect', 'none', 'amount', v_amt, 'captured', '{}');
    ELSE
      RAISE EXCEPTION 'a discount needs discount_type_id, promotion_id or coupon_id';
    END IF;
  END LOOP;
  IF v_nonstack AND v_n_disc > 1 THEN RAISE EXCEPTION 'a non-stackable discount cannot be combined'; END IF;
  IF v_has_promo AND EXISTS (SELECT 1 FROM jsonb_array_elements(v_discounts) x WHERE (x ->> 'excludes_promotions')::boolean) THEN
    RAISE EXCEPTION 'this statutory discount cannot be combined with promotions';
  END IF;

  -- net and tax ------------------------------------------------------------------
  IF v_effect IN ('vat_exempt','zero_rated') THEN
    v_net := round(v_excl, v_mu) - v_disc_excl - v_disc_incl;
    v_tax := 0;
    v_total := v_net;
    v_bucket := v_effect;
    v_detail := jsonb_build_array(jsonb_build_object('bucket', v_bucket, 'base', v_net, 'amount', 0));
  ELSE
    v_net_incl := v_incl_amt - v_disc_incl - v_disc_excl * v_factor;
    v_net_excl := (v_net_incl - v_fixed) / v_factor;
    v_run := v_net_excl;
    FOR r IN SELECT * FROM tax.rates_for(p_loc.tax_jurisdiction_id, v_taxcat, p_business_date)
              ORDER BY is_compound, priority LOOP
      v_t := CASE WHEN r.calc_method = 'fixed_per_unit' THEN r.rate * v_qty
                  WHEN r.is_compound THEN v_run * r.rate / 100
                  ELSE v_net_excl * r.rate / 100 END;
      v_t := round(v_t, v_mu);
      v_run := v_run + v_t;
      v_tax := v_tax + v_t;
      v_detail := v_detail || jsonb_build_object('tax_rate_id', r.id, 'tax_code', r.tax_code, 'rate', r.rate,
                    'bucket', r.report_bucket, 'base', round(v_net_excl, v_mu), 'amount', v_t);
    END LOOP;
    IF v_incl THEN
      v_total := round(v_net_incl, v_mu);
      v_net := v_total - v_tax;                    -- rounding absorbed in the base
    ELSE
      v_net := round(v_net_excl, v_mu);
      v_total := v_net + v_tax;
    END IF;
    v_bucket := COALESCE(v_bucket, 'vat_exempt');
    IF jsonb_array_length(v_detail) = 0 THEN
      v_detail := jsonb_build_array(jsonb_build_object('bucket', v_bucket, 'base', v_net, 'amount', 0));
    END IF;
  END IF;

  RETURN jsonb_build_object(
    'variant_id', v_variant, 'product_id', v_prod.id, 'modifier_option_id', v_option.id,
    'sku', v_sku, 'name', v_name, 'uom_id', v_uom, 'qty', v_qty, 'qty_base', v_qty_base,
    'lot_id', p_line -> 'lot_id', 'serial_id', p_line -> 'serial_id',
    'unit_price', v_unit, 'list_price', v_list, 'price_list_id', v_pl_id,
    'price_list_item_id', v_pli_id, 'prices_include_tax', v_incl,
    'price_override_by', v_override, 'price_mismatch', v_mismatch,
    'gross', v_gross, 'discount_total', v_disc_excl + v_disc_incl, 'net', v_net,
    'tax_category_id', v_taxcat, 'tax_bucket', v_bucket, 'tax_total', v_tax, 'line_total', v_total,
    'tax_detail', v_detail, 'discounts', v_discounts);
END $$;

-- ---------------------------------------------------------------- post_sale --
-- Payload (keys optional unless noted):
-- { "client_txn_id"*, "id", "terminal_id", "location_id", "cash_session_id",
--   "cashier_membership_id", "customer_id", "channel", "doc_type", "doc_no" (offline),
--   "is_offline", "captured_at", "business_date", "currency_code", "notes",
--   "lines"*: [{ "variant_id"*, "uom_id", "qty"*, "unit_price", "lot_id", "serial_id",
--                "discounts": [{"discount_type_id"|"promotion_id"|"coupon_id", "value", "amount",
--                               "approved_by", "captured": {...}}],
--                "modifiers": [{"modifier_option_id"*, "qty"}] }],
--   "payments"*: [{ "tender_type_id"*, "amount"*, "currency_code", "reference", "card_last4",
--                   "auth_code", "stored_value_account_id" }] }
-- Returns {sale_id, business_date, doc_no, duplicate, total, change, warnings}.
CREATE FUNCTION sales.post_sale(p jsonb) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  v_tenant   uuid := app.current_tenant_id();
  v_txn      uuid := (p ->> 'client_txn_id')::uuid;
  v_reg      sales.client_txn_registry%ROWTYPE;
  t          org.terminals%ROWTYPE;
  l          org.locations%ROWTYPE;
  v_tn       platform.tenants%ROWTYPE;
  v_sale     sales.sales%ROWTYPE;
  v_id       uuid := COALESCE((p ->> 'id')::uuid, uuidv7());
  v_at       timestamptz := COALESCE((p ->> 'captured_at')::timestamptz, now());
  v_offline  boolean := COALESCE((p ->> 'is_offline')::boolean, false);
  v_bd       date;
  v_ccy      char(3);
  v_mu       integer;
  v_doc_type text := COALESCE(p ->> 'doc_type', 'sales_invoice');
  v_channel  text := COALESCE(p ->> 'channel', 'pos');
  v_doc_no   text := NULLIF(p ->> 'doc_no', '');
  v_seq      org.document_sequences%ROWTYPE;
  v_num      bigint;
  v_session  sales.cash_sessions%ROWTYPE;
  v_cgroup   uuid;
  v_cashier  uuid := (p ->> 'cashier_membership_id')::uuid;
  v_fx_base  numeric;
  ln jsonb; md jsonb; pl jsonb; mpl jsonb; d jsonb; pay jsonb;
  v_line_no  integer := 0; v_line_id uuid; v_parent_id uuid;
  v_pays     jsonb := '[]'; v_paid numeric := 0; v_change numeric; v_idx integer; v_last_change integer;
  tt         sales.tender_types%ROWTYPE;
  v_pccy     char(3); v_fx numeric; v_local numeric; v_pay_id uuid; v_sva uuid;
  v_cost     numeric; v_warn jsonb := '[]'; x record;
BEGIN
  IF v_tenant IS NULL THEN RAISE EXCEPTION 'post_sale: no tenant context'; END IF;
  IF v_txn IS NULL THEN RAISE EXCEPTION 'client_txn_id is required'; END IF;

  -- 1. idempotency (before any validation: a re-sent sale is always accepted)
  SELECT * INTO v_reg FROM sales.client_txn_registry WHERE tenant_id = v_tenant AND client_txn_id = v_txn;
  IF FOUND THEN
    RETURN jsonb_build_object('sale_id', v_reg.doc_id, 'business_date', v_reg.business_date, 'duplicate', true,
      'doc_no', (SELECT doc_no FROM sales.sales WHERE tenant_id = v_tenant AND business_date = v_reg.business_date AND id = v_reg.doc_id));
  END IF;
  IF jsonb_array_length(COALESCE(p -> 'lines', '[]')) = 0 THEN RAISE EXCEPTION 'a sale needs at least one line'; END IF;

  -- where / when -------------------------------------------------------------
  IF p ? 'terminal_id' THEN
    SELECT * INTO t FROM org.terminals WHERE tenant_id = v_tenant AND id = (p ->> 'terminal_id')::uuid;
    IF NOT FOUND THEN RAISE EXCEPTION 'terminal % not found', p ->> 'terminal_id'; END IF;
    IF t.status <> 'active' THEN RAISE EXCEPTION 'terminal % is %', t.code, t.status; END IF;
  ELSIF v_channel = 'pos' THEN
    RAISE EXCEPTION 'terminal_id is required for POS sales';
  END IF;
  SELECT * INTO l FROM org.locations
   WHERE tenant_id = v_tenant AND id = COALESCE(t.location_id, (p ->> 'location_id')::uuid);
  IF NOT FOUND THEN RAISE EXCEPTION 'location not found'; END IF;
  IF NOT l.is_sellable THEN RAISE EXCEPTION 'location % is not sellable', l.code; END IF;
  SELECT * INTO v_tn FROM platform.tenants WHERE id = v_tenant;
  v_bd  := COALESCE((p ->> 'business_date')::date, (v_at AT TIME ZONE l.timezone)::date);
  v_ccy := COALESCE(p ->> 'currency_code', l.currency_code);
  SELECT minor_units INTO v_mu FROM ref.currencies WHERE code = v_ccy;
  v_fx_base := CASE WHEN v_ccy = v_tn.base_currency THEN 1
                    ELSE finance.rate_at(v_ccy, v_tn.base_currency, 'spot', v_at) END;
  IF v_fx_base IS NULL THEN RAISE EXCEPTION 'no exchange rate % -> %', v_ccy, v_tn.base_currency; END IF;

  INSERT INTO sales.client_txn_registry (tenant_id, client_txn_id, doc_kind, doc_id, business_date, terminal_id)
  VALUES (v_tenant, v_txn, 'sale', v_id, v_bd, t.id)
  ON CONFLICT DO NOTHING;
  IF NOT FOUND THEN                                 -- lost a race with the same client_txn_id
    SELECT * INTO v_reg FROM sales.client_txn_registry WHERE tenant_id = v_tenant AND client_txn_id = v_txn;
    RETURN jsonb_build_object('sale_id', v_reg.doc_id, 'business_date', v_reg.business_date, 'duplicate', true);
  END IF;

  -- cash session ----------------------------------------------------------------
  IF p ? 'cash_session_id' THEN
    SELECT * INTO v_session FROM sales.cash_sessions WHERE tenant_id = v_tenant AND id = (p ->> 'cash_session_id')::uuid;
    IF NOT FOUND OR v_session.terminal_id IS DISTINCT FROM t.id THEN RAISE EXCEPTION 'cash session does not belong to this terminal'; END IF;
    IF v_session.status <> 'open' AND NOT v_offline THEN RAISE EXCEPTION 'cash session is closed'; END IF;
  ELSIF t.id IS NOT NULL THEN
    SELECT * INTO v_session FROM sales.cash_sessions WHERE tenant_id = v_tenant AND terminal_id = t.id AND status = 'open';
  END IF;

  -- 2. document number -----------------------------------------------------------
  SELECT * INTO v_seq FROM org.document_sequences
   WHERE tenant_id = v_tenant AND doc_type = v_doc_type AND scope_type = 'terminal' AND scope_id = t.id;
  IF v_doc_no IS NOT NULL THEN
    IF v_seq.id IS NULL THEN RAISE EXCEPTION 'terminal has no % sequence for offline numbers', v_doc_type; END IF;
    IF left(v_doc_no, length(v_seq.prefix)) <> v_seq.prefix
       OR right(v_doc_no, length(v_seq.suffix)) <> v_seq.suffix THEN
      RAISE EXCEPTION 'doc_no % does not match the terminal sequence format', v_doc_no;
    END IF;
    v_num := NULLIF(substr(v_doc_no, length(v_seq.prefix) + 1, length(v_doc_no) - length(v_seq.prefix) - length(v_seq.suffix)), '')::bigint;
    UPDATE org.sequence_blocks b
       SET last_used = greatest(COALESCE(b.last_used, v_num), v_num),
           status = CASE WHEN greatest(COALESCE(b.last_used, v_num), v_num) = b.range_end THEN 'exhausted' ELSE b.status END
     WHERE b.tenant_id = v_tenant AND b.sequence_id = v_seq.id AND b.terminal_id = t.id
       AND v_num BETWEEN b.range_start AND b.range_end AND b.status IN ('active','exhausted');
    IF NOT FOUND THEN
      RAISE EXCEPTION 'doc_no % is outside the terminal''s reserved number blocks', v_doc_no;
    END IF;
  ELSIF v_seq.id IS NOT NULL THEN
    v_doc_no := org.next_document_number(v_seq.id);
  ELSE
    v_doc_no := org.issue_document_number(v_doc_type, l.id);
    IF v_doc_no IS NULL THEN RAISE EXCEPTION 'no % numbering sequence is configured', v_doc_type; END IF;
  END IF;

  -- customer / cashier -------------------------------------------------------------
  IF p ? 'customer_id' THEN
    SELECT customer_group_id INTO v_cgroup FROM crm.customers
     WHERE tenant_id = v_tenant AND id = (p ->> 'customer_id')::uuid AND status IN ('active','inactive');
    IF NOT FOUND THEN RAISE EXCEPTION 'customer not found or blocked'; END IF;
  END IF;

  PERFORM app.begin_posting();

  -- 3. header ------------------------------------------------------------------------
  INSERT INTO sales.sales (tenant_id, business_date, id, location_id, terminal_id, cash_session_id,
    cashier_membership_id, customer_id, channel, doc_type, doc_no, client_txn_id, currency_code,
    base_currency, fx_rate, is_offline, captured_at, synced_at, notes)
  VALUES (v_tenant, v_bd, v_id, l.id, t.id, v_session.id, v_cashier, (p ->> 'customer_id')::uuid,
    v_channel, v_doc_type, v_doc_no, v_txn, v_ccy, v_tn.base_currency, v_fx_base, v_offline, v_at,
    CASE WHEN v_offline THEN now() END, p ->> 'notes')
  RETURNING * INTO v_sale;

  -- lines (+ modifiers as child lines) ------------------------------------------------
  FOR ln IN SELECT * FROM jsonb_array_elements(p -> 'lines') LOOP
    pl := sales.price_line(ln, l, v_bd, v_at, v_channel, v_ccy, v_cgroup, v_cashier, v_offline);
    v_line_no := v_line_no + 1;
    INSERT INTO sales.sale_lines (tenant_id, business_date, id, sale_id, location_id, line_no, line_type,
      variant_id, product_id, sku, name, uom_id, qty, qty_base, lot_id, serial_id, unit_price, list_price,
      price_list_item_id, price_override_by, price_mismatch, gross, discount_total, net, tax_category_id,
      tax_bucket, tax_total, line_total, tax_detail)
    VALUES (v_tenant, v_bd, COALESCE((ln ->> 'id')::uuid, uuidv7()), v_id, l.id, v_line_no, 'item',
      (pl ->> 'variant_id')::uuid, (pl ->> 'product_id')::uuid, pl ->> 'sku', pl ->> 'name', (pl ->> 'uom_id')::uuid,
      (pl ->> 'qty')::numeric, (pl ->> 'qty_base')::numeric, (pl ->> 'lot_id')::uuid, (pl ->> 'serial_id')::uuid,
      (pl ->> 'unit_price')::numeric, (pl ->> 'list_price')::numeric, (pl ->> 'price_list_item_id')::uuid,
      (pl ->> 'price_override_by')::uuid, (pl ->> 'price_mismatch')::boolean, (pl ->> 'gross')::numeric,
      (pl ->> 'discount_total')::numeric, (pl ->> 'net')::numeric, (pl ->> 'tax_category_id')::uuid,
      pl ->> 'tax_bucket', (pl ->> 'tax_total')::numeric, (pl ->> 'line_total')::numeric, pl -> 'tax_detail')
    RETURNING id INTO v_parent_id;
    IF (pl ->> 'price_mismatch')::boolean THEN
      v_warn := v_warn || jsonb_build_object('line_no', v_line_no, 'warning', 'price_mismatch',
                                             'device_price', pl -> 'unit_price', 'server_price', pl -> 'list_price');
    END IF;
    FOR d IN SELECT * FROM jsonb_array_elements(pl -> 'discounts') LOOP
      INSERT INTO sales.sale_line_discounts (tenant_id, business_date, sale_id, sale_line_id, discount_type_id,
        promotion_id, coupon_id, code, calc_method, value, basis, tax_effect, amount, approved_by, captured)
      VALUES (v_tenant, v_bd, v_id, v_parent_id, (d ->> 'discount_type_id')::uuid, (d ->> 'promotion_id')::uuid,
        (d ->> 'coupon_id')::uuid, d ->> 'code', d ->> 'calc_method', (d ->> 'value')::numeric, d ->> 'basis',
        d ->> 'tax_effect', (d ->> 'amount')::numeric, (d ->> 'approved_by')::uuid, COALESCE(d -> 'captured', '{}'));
    END LOOP;

    FOR md IN SELECT * FROM jsonb_array_elements(COALESCE(ln -> 'modifiers', '[]')) LOOP
      mpl := sales.price_line(md || jsonb_build_object('qty', COALESCE(md -> 'qty', '1'::jsonb)), l, v_bd, v_at,
               v_channel, v_ccy, v_cgroup, v_cashier, v_offline, pl);
      v_line_no := v_line_no + 1;
      INSERT INTO sales.sale_lines (tenant_id, business_date, sale_id, location_id, line_no, parent_line_id,
        line_type, variant_id, product_id, modifier_option_id, sku, name, uom_id, qty, qty_base, unit_price,
        list_price, price_mismatch, gross, discount_total, net, tax_category_id, tax_bucket, tax_total,
        line_total, tax_detail)
      VALUES (v_tenant, v_bd, v_id, l.id, v_line_no, v_parent_id, 'modifier', (mpl ->> 'variant_id')::uuid,
        (mpl ->> 'product_id')::uuid, (mpl ->> 'modifier_option_id')::uuid, mpl ->> 'sku', mpl ->> 'name',
        (mpl ->> 'uom_id')::uuid, (mpl ->> 'qty')::numeric, (mpl ->> 'qty_base')::numeric,
        (mpl ->> 'unit_price')::numeric, (mpl ->> 'list_price')::numeric, (mpl ->> 'price_mismatch')::boolean,
        (mpl ->> 'gross')::numeric, (mpl ->> 'discount_total')::numeric, (mpl ->> 'net')::numeric,
        (mpl ->> 'tax_category_id')::uuid, mpl ->> 'tax_bucket', (mpl ->> 'tax_total')::numeric,
        (mpl ->> 'line_total')::numeric, mpl -> 'tax_detail');
    END LOOP;
  END LOOP;

  -- taxes per sale x rate / bucket -------------------------------------------------------
  INSERT INTO sales.sale_taxes (tenant_id, business_date, sale_id, tax_rate_id, tax_code, rate, report_bucket, taxable_base, tax_amount)
  SELECT v_tenant, v_bd, v_id, (e ->> 'tax_rate_id')::uuid, e ->> 'tax_code', (e ->> 'rate')::numeric, e ->> 'bucket',
         sum((e ->> 'base')::numeric), sum((e ->> 'amount')::numeric)
    FROM sales.sale_lines sl, jsonb_array_elements(sl.tax_detail) e
   WHERE sl.tenant_id = v_tenant AND sl.business_date = v_bd AND sl.sale_id = v_id
   GROUP BY 4, 5, 6, 7;

  UPDATE sales.sales s SET
    subtotal = agg.gross, discount_total = agg.disc, tax_total = agg.tax, total = agg.total,
    total_base = round(agg.total * v_fx_base, 4), price_mismatch = agg.mismatch,
    vatable_sales    = COALESCE((SELECT sum(taxable_base) FROM sales.sale_taxes st WHERE st.tenant_id = v_tenant AND st.business_date = v_bd AND st.sale_id = v_id AND st.report_bucket = 'vatable' AND (st.tax_code IS NULL OR st.tax_code = 'VAT')), 0),
    vat_exempt_sales = COALESCE((SELECT sum(taxable_base) FROM sales.sale_taxes st WHERE st.tenant_id = v_tenant AND st.business_date = v_bd AND st.sale_id = v_id AND st.report_bucket = 'vat_exempt'), 0),
    zero_rated_sales = COALESCE((SELECT sum(taxable_base) FROM sales.sale_taxes st WHERE st.tenant_id = v_tenant AND st.business_date = v_bd AND st.sale_id = v_id AND st.report_bucket = 'zero_rated'), 0),
    vat_amount       = COALESCE((SELECT sum(tax_amount) FROM sales.sale_taxes st WHERE st.tenant_id = v_tenant AND st.business_date = v_bd AND st.sale_id = v_id AND st.report_bucket = 'vatable'), 0)
    FROM (SELECT sum(gross) AS gross, sum(discount_total) AS disc, sum(tax_total) AS tax, sum(line_total) AS total,
                 bool_or(price_mismatch) AS mismatch
            FROM sales.sale_lines WHERE tenant_id = v_tenant AND business_date = v_bd AND sale_id = v_id) agg
   WHERE s.tenant_id = v_tenant AND s.business_date = v_bd AND s.id = v_id
  RETURNING s.* INTO v_sale;

  -- 3b. payments ---------------------------------------------------------------------------
  IF jsonb_array_length(COALESCE(p -> 'payments', '[]')) = 0 AND v_sale.total > 0 THEN
    RAISE EXCEPTION 'payments are required';
  END IF;
  v_idx := 0;
  FOR pay IN SELECT * FROM jsonb_array_elements(COALESCE(p -> 'payments', '[]')) LOOP
    v_idx := v_idx + 1;
    SELECT * INTO tt FROM sales.effective_tenders(l.id) e WHERE e.id = (pay ->> 'tender_type_id')::uuid;
    IF NOT FOUND THEN RAISE EXCEPTION 'tender % is not enabled at %', pay ->> 'tender_type_id', l.code; END IF;
    IF tt.requires_reference AND COALESCE(pay ->> 'reference', '') = '' THEN
      RAISE EXCEPTION 'tender % requires a reference', tt.code;
    END IF;
    v_pccy := COALESCE(pay ->> 'currency_code', tt.currency_code, v_ccy);
    v_fx := CASE WHEN v_pccy = v_ccy THEN 1
                 ELSE COALESCE(finance.rate_at(v_pccy, v_ccy, 'pos_tender', v_at), finance.rate_at(v_pccy, v_ccy, 'spot', v_at)) END;
    IF v_fx IS NULL THEN RAISE EXCEPTION 'no exchange rate % -> %', v_pccy, v_ccy; END IF;
    v_local := round((pay ->> 'amount')::numeric * v_fx, v_mu);
    IF (pay ->> 'amount')::numeric <= 0 THEN RAISE EXCEPTION 'payment amounts must be positive'; END IF;
    v_paid := v_paid + v_local;
    IF tt.allows_change THEN v_last_change := v_idx; END IF;
    v_pays := v_pays || jsonb_build_object('tt', to_jsonb(tt), 'p', pay, 'ccy', v_pccy, 'fx', v_fx, 'local', v_local);
  END LOOP;
  v_change := v_paid - v_sale.total;
  IF v_change < 0 THEN RAISE EXCEPTION 'payment is short by % %', -v_change, v_ccy; END IF;
  IF v_change > 0 AND v_last_change IS NULL THEN RAISE EXCEPTION 'overpayment needs a tender that gives change (cash)'; END IF;

  v_idx := 0;
  FOR pay IN SELECT * FROM jsonb_array_elements(v_pays) LOOP
    v_idx := v_idx + 1;
    INSERT INTO sales.sale_payments (tenant_id, business_date, sale_id, location_id, line_no, tender_type_id,
      tender_kind, currency_code, amount, fx_rate, amount_local, change_given, amount_base, reference,
      card_last4, auth_code, stored_value_account_id)
    VALUES (v_tenant, v_bd, v_id, l.id, v_idx, (pay -> 'tt' ->> 'id')::uuid, pay -> 'tt' ->> 'kind',
      pay ->> 'ccy', (pay -> 'p' ->> 'amount')::numeric, (pay ->> 'fx')::numeric, (pay ->> 'local')::numeric,
      CASE WHEN v_idx = v_last_change THEN v_change ELSE 0 END,
      round(((pay ->> 'local')::numeric - CASE WHEN v_idx = v_last_change THEN v_change ELSE 0 END) * v_fx_base, 4),
      pay -> 'p' ->> 'reference', pay -> 'p' ->> 'card_last4', pay -> 'p' ->> 'auth_code',
      (pay -> 'p' ->> 'stored_value_account_id')::uuid)
    RETURNING id INTO v_pay_id;

    IF pay -> 'tt' ->> 'kind' IN ('gift_card','store_credit','loyalty_points') THEN
      PERFORM sales.hook_capture_stored_value(v_id, v_bd, v_pay_id, pay -> 'tt' ->> 'kind',
                                              (pay ->> 'local')::numeric, pay -> 'p');
    END IF;

    -- 6. cash ledger (tender currency in, change out in sale currency)
    IF pay -> 'tt' ->> 'kind' = 'cash' THEN
      IF v_session.id IS NULL THEN RAISE EXCEPTION 'cash tenders need an open cash session'; END IF;
      INSERT INTO sales.cash_movements (tenant_id, cash_session_id, location_id, currency_code, movement_type,
                                        amount, source_doc_type, source_doc_id)
      VALUES (v_tenant, v_session.id, l.id, pay ->> 'ccy', 'sale_cash', (pay -> 'p' ->> 'amount')::numeric, 'sale', v_id);
      IF v_idx = v_last_change AND v_change > 0 THEN
        INSERT INTO sales.cash_movements (tenant_id, cash_session_id, location_id, currency_code, movement_type,
                                          amount, source_doc_type, source_doc_id)
        VALUES (v_tenant, v_session.id, l.id, v_ccy, 'change_given', -v_change, 'sale', v_id);
      END IF;
    END IF;
  END LOOP;

  -- 4 + 5. stock --------------------------------------------------------------------------------
  FOR x IN SELECT * FROM sales.sale_lines
            WHERE tenant_id = v_tenant AND business_date = v_bd AND sale_id = v_id AND variant_id IS NOT NULL
            ORDER BY line_no LOOP
    v_cost := inventory.consume_variant(l.id, x.variant_id, x.qty_base, 'sale', 'sale', v_id, x.id, v_bd, v_at,
                                        x.lot_id, x.serial_id);
    UPDATE sales.sale_lines SET cost_total = v_cost, unit_cost = round(v_cost / x.qty, 4)
     WHERE tenant_id = v_tenant AND business_date = v_bd AND id = x.id;
  END LOOP;

  UPDATE sales.sales s
     SET paid_total = v_paid, change_total = v_change,
         cost_total = (SELECT COALESCE(sum(cost_total), 0) FROM sales.sale_lines
                        WHERE tenant_id = v_tenant AND business_date = v_bd AND sale_id = v_id)
   WHERE s.tenant_id = v_tenant AND s.business_date = v_bd AND s.id = v_id
  RETURNING s.* INTO v_sale;

  -- 7. fiscal counters --------------------------------------------------------------------------
  IF t.id IS NOT NULL THEN
    INSERT INTO sales.terminal_fiscal_counters AS c (tenant_id, terminal_id, location_id, accumulated_grand_total,
                                                     last_invoice_no, sales_count)
    VALUES (v_tenant, t.id, l.id, v_sale.total, v_doc_no, 1)
    ON CONFLICT (tenant_id, terminal_id) DO UPDATE
       SET accumulated_grand_total = c.accumulated_grand_total + EXCLUDED.accumulated_grand_total,
           last_invoice_no = CASE WHEN c.last_invoice_no IS NULL OR EXCLUDED.last_invoice_no > c.last_invoice_no
                                  THEN EXCLUDED.last_invoice_no ELSE c.last_invoice_no END,
           sales_count = c.sales_count + 1, updated_at = now();
  END IF;

  -- 8. outbox + hooks ----------------------------------------------------------------------------
  PERFORM app.emit_event('sale', v_id, 'sale.completed', jsonb_build_object(
    'sale_id', v_id, 'business_date', v_bd, 'doc_no', v_doc_no, 'location_id', l.id, 'terminal_id', t.id,
    'customer_id', v_sale.customer_id, 'currency_code', v_ccy, 'total', v_sale.total, 'is_offline', v_offline));
  PERFORM sales.hook_after_sale('sale.completed', v_id, v_bd, v_id);

  PERFORM app.end_posting();
  RETURN jsonb_build_object('sale_id', v_id, 'business_date', v_bd, 'doc_no', v_doc_no, 'duplicate', false,
                            'total', v_sale.total, 'change', v_change, 'warnings', v_warn);
END $$;

-- ---------------------------------------------------------------- void_sale --
-- Same business date, and the cash session (if any) must still be open.
-- Reverses every stock movement at its original cost and the drawer cash.
-- The accumulated grand total is NOT reduced; voids are counted instead.
CREATE FUNCTION sales.void_sale(p_sale_id uuid, p_business_date date, p_reason text)
RETURNS sales.sales LANGUAGE plpgsql AS $$
DECLARE
  s sales.sales%ROWTYPE; m record; c record;
BEGIN
  IF COALESCE(trim(p_reason), '') = '' THEN RAISE EXCEPTION 'a void reason is required'; END IF;
  SELECT * INTO s FROM sales.sales
   WHERE tenant_id = app.current_tenant_id() AND business_date = p_business_date AND id = p_sale_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'sale not found'; END IF;
  IF s.status <> 'completed' THEN RAISE EXCEPTION 'sale is already %', s.status; END IF;
  IF s.business_date <> org.location_business_date(s.location_id) THEN
    RAISE EXCEPTION 'only sales of the current business date can be voided; use a return';
  END IF;
  IF s.cash_session_id IS NOT NULL AND (SELECT status FROM sales.cash_sessions
       WHERE tenant_id = s.tenant_id AND id = s.cash_session_id) <> 'open' THEN
    RAISE EXCEPTION 'the cash session of this sale is closed; use a return';
  END IF;
  IF EXISTS (SELECT 1 FROM sales.sale_returns WHERE tenant_id = s.tenant_id AND original_sale_id = s.id) THEN
    RAISE EXCEPTION 'a sale with returns cannot be voided';
  END IF;

  PERFORM app.begin_posting();
  FOR m IN SELECT * FROM inventory.stock_movements
            WHERE tenant_id = s.tenant_id AND source_doc_type = 'sale' AND source_doc_id = s.id
              AND business_date = s.business_date
  LOOP
    PERFORM inventory.post_movement(
      p_location_id => m.location_id, p_variant_id => m.variant_id, p_qty => -m.qty,
      p_movement_type => 'sale_void', p_unit_cost => m.unit_cost, p_lot_id => m.lot_id, p_serial_id => m.serial_id,
      p_source_doc_type => 'sale_void', p_source_doc_id => s.id, p_source_line_id => m.source_line_id);
  END LOOP;
  FOR c IN SELECT currency_code, sum(amount) AS amt FROM sales.cash_movements
            WHERE tenant_id = s.tenant_id AND source_doc_type = 'sale' AND source_doc_id = s.id
            GROUP BY currency_code HAVING sum(amount) <> 0
  LOOP
    INSERT INTO sales.cash_movements (tenant_id, cash_session_id, location_id, currency_code, movement_type,
                                      amount, reason, source_doc_type, source_doc_id)
    VALUES (s.tenant_id, s.cash_session_id, s.location_id, c.currency_code, 'void_cash', -c.amt, p_reason, 'sale_void', s.id);
  END LOOP;
  UPDATE sales.sale_payments SET status = 'voided'
   WHERE tenant_id = s.tenant_id AND business_date = s.business_date AND sale_id = s.id;
  UPDATE sales.sales SET status = 'voided', void_reason = p_reason, voided_by = app.current_user_id(), voided_at = now()
   WHERE tenant_id = s.tenant_id AND business_date = s.business_date AND id = s.id RETURNING * INTO s;
  IF s.terminal_id IS NOT NULL THEN
    UPDATE sales.terminal_fiscal_counters
       SET void_count = void_count + 1, void_amount = void_amount + s.total, updated_at = now()
     WHERE tenant_id = s.tenant_id AND terminal_id = s.terminal_id;
  END IF;
  PERFORM app.emit_event('sale', s.id, 'sale.voided', jsonb_build_object(
    'sale_id', s.id, 'business_date', s.business_date, 'doc_no', s.doc_no, 'total', s.total, 'reason', p_reason));
  PERFORM sales.hook_after_sale('sale.voided', s.id, s.business_date, s.id);
  PERFORM app.end_posting();
  RETURN s;
END $$;

-- -------------------------------------------------------------- post_return --
-- { "client_txn_id"*, "original_sale_id"*, "original_business_date"*, "reason"*,
--   "terminal_id", "cash_session_id",
--   "lines"*: [{"original_line_id"*, "qty"*, "restock": true}],
--   "refunds"*: [{"tender_type_id"*, "amount"*, "currency_code", "reference", "stored_value_account_id"}] }
-- Restocking reverses the original line's 'sale' movements pro rata (same lots
-- and cost). Recipe ingredients are never restocked.
CREATE FUNCTION sales.post_return(p jsonb) RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  v_tenant uuid := app.current_tenant_id();
  v_txn    uuid := (p ->> 'client_txn_id')::uuid;
  v_reg    sales.client_txn_registry%ROWTYPE;
  s        sales.sales%ROWTYPE;
  t        org.terminals%ROWTYPE;
  l        org.locations%ROWTYPE;
  v_ret    sales.sale_returns%ROWTYPE;
  v_id     uuid := uuidv7();
  v_bd     date;
  v_mu     integer;
  v_session sales.cash_sessions%ROWTYPE;
  ln jsonb; ol sales.sale_lines%ROWTYPE; v_qty numeric; v_prev_qty numeric; v_prev_ref numeric; v_prev_tax numeric;
  v_frac numeric; v_ref numeric; v_tax numeric; m record; v_rl uuid;
  rf jsonb; tt sales.tender_types%ROWTYPE; v_ccy char(3); v_fx numeric; v_local numeric; v_paid numeric := 0;
  v_doc_no text;
BEGIN
  IF v_txn IS NULL THEN RAISE EXCEPTION 'client_txn_id is required'; END IF;
  IF COALESCE(trim(p ->> 'reason'), '') = '' THEN RAISE EXCEPTION 'a return reason is required'; END IF;
  SELECT * INTO v_reg FROM sales.client_txn_registry WHERE tenant_id = v_tenant AND client_txn_id = v_txn;
  IF FOUND THEN RETURN jsonb_build_object('return_id', v_reg.doc_id, 'duplicate', true); END IF;

  SELECT * INTO s FROM sales.sales WHERE tenant_id = v_tenant
     AND business_date = (p ->> 'original_business_date')::date AND id = (p ->> 'original_sale_id')::uuid;
  IF NOT FOUND THEN RAISE EXCEPTION 'original sale not found'; END IF;
  IF s.status <> 'completed' THEN RAISE EXCEPTION 'sale is %, it cannot be returned', s.status; END IF;
  IF p ? 'terminal_id' THEN
    SELECT * INTO t FROM org.terminals WHERE tenant_id = v_tenant AND id = (p ->> 'terminal_id')::uuid;
  END IF;
  SELECT * INTO l FROM org.locations WHERE tenant_id = v_tenant AND id = COALESCE(t.location_id, s.location_id);
  v_bd := org.location_business_date(l.id);
  SELECT minor_units INTO v_mu FROM ref.currencies WHERE code = s.currency_code;
  IF p ? 'cash_session_id' THEN
    SELECT * INTO v_session FROM sales.cash_sessions WHERE tenant_id = v_tenant AND id = (p ->> 'cash_session_id')::uuid AND status = 'open';
  ELSIF t.id IS NOT NULL THEN
    SELECT * INTO v_session FROM sales.cash_sessions WHERE tenant_id = v_tenant AND terminal_id = t.id AND status = 'open';
  END IF;

  INSERT INTO sales.client_txn_registry (tenant_id, client_txn_id, doc_kind, doc_id, business_date, terminal_id)
  VALUES (v_tenant, v_txn, 'return', v_id, v_bd, t.id) ON CONFLICT DO NOTHING;
  IF NOT FOUND THEN RETURN jsonb_build_object('duplicate', true); END IF;

  v_doc_no := COALESCE(
    (SELECT org.next_document_number(id) FROM org.document_sequences
      WHERE tenant_id = v_tenant AND doc_type = 'sales_return' AND scope_type = 'terminal' AND scope_id = t.id),
    org.issue_document_number('sales_return', l.id),
    'R-' || s.doc_no || '-' || (SELECT count(*) + 1 FROM sales.sale_returns WHERE tenant_id = v_tenant AND original_sale_id = s.id));

  PERFORM app.begin_posting();
  INSERT INTO sales.sale_returns (tenant_id, id, business_date, location_id, terminal_id, cash_session_id,
    original_sale_id, original_business_date, doc_no, client_txn_id, reason, currency_code)
  VALUES (v_tenant, v_id, v_bd, l.id, t.id, v_session.id, s.id, s.business_date, v_doc_no, v_txn, p ->> 'reason', s.currency_code)
  RETURNING * INTO v_ret;

  FOR ln IN SELECT * FROM jsonb_array_elements(COALESCE(p -> 'lines', '[]')) LOOP
    SELECT * INTO ol FROM sales.sale_lines WHERE tenant_id = v_tenant AND business_date = s.business_date
       AND sale_id = s.id AND id = (ln ->> 'original_line_id')::uuid FOR UPDATE;
    IF NOT FOUND THEN RAISE EXCEPTION 'line % is not part of the sale', ln ->> 'original_line_id'; END IF;
    v_qty := (ln ->> 'qty')::numeric;
    SELECT COALESCE(sum(qty), 0), COALESCE(sum(refund_amount), 0), COALESCE(sum(tax_amount), 0)
      INTO v_prev_qty, v_prev_ref, v_prev_tax
      FROM sales.sale_return_lines WHERE tenant_id = v_tenant AND original_line_id = ol.id;
    IF v_qty IS NULL OR v_qty <= 0 OR v_qty > ol.qty - v_prev_qty THEN
      RAISE EXCEPTION 'return qty % exceeds the % still returnable for %', v_qty, ol.qty - v_prev_qty, COALESCE(ol.sku, ol.name);
    END IF;
    v_frac := v_qty / ol.qty;
    IF v_qty = ol.qty - v_prev_qty THEN                -- last return of the line: exact remainder
      v_ref := ol.line_total - v_prev_ref; v_tax := ol.tax_total - v_prev_tax;
    ELSE
      v_ref := round(ol.line_total * v_frac, v_mu); v_tax := round(ol.tax_total * v_frac, v_mu);
    END IF;
    INSERT INTO sales.sale_return_lines (tenant_id, return_id, original_line_id, original_business_date, variant_id,
                                         qty, refund_amount, net, tax_amount, tax_bucket, restock)
    VALUES (v_tenant, v_id, ol.id, ol.business_date, ol.variant_id, v_qty, v_ref, v_ref - v_tax, v_tax,
            ol.tax_bucket, COALESCE((ln ->> 'restock')::boolean, true))
    RETURNING id INTO v_rl;

    IF COALESCE((ln ->> 'restock')::boolean, true) THEN
      FOR m IN SELECT * FROM inventory.stock_movements
                WHERE tenant_id = v_tenant AND source_doc_type = 'sale' AND source_doc_id = s.id
                  AND source_line_id = ol.id AND movement_type = 'sale' AND business_date = s.business_date
      LOOP
        IF m.serial_id IS NOT NULL AND v_frac <> 1 THEN
          RAISE EXCEPTION 'serial-tracked lines are returned whole';
        END IF;
        PERFORM inventory.post_movement(
          p_location_id => l.id, p_variant_id => m.variant_id, p_qty => round(-m.qty * v_frac, 4),
          p_movement_type => 'sale_return', p_unit_cost => m.unit_cost, p_lot_id => m.lot_id,
          p_serial_id => m.serial_id, p_source_doc_type => 'sale_return', p_source_doc_id => v_id,
          p_source_line_id => v_rl);
      END LOOP;
    END IF;
  END LOOP;

  UPDATE sales.sale_returns r SET
     refund_total = x.ref, tax_total = x.tax,
     vatable_sales = x.vatable, vat_exempt_sales = x.exempt, zero_rated_sales = x.zero, vat_amount = x.vat
    FROM (SELECT COALESCE(sum(refund_amount), 0) AS ref, COALESCE(sum(tax_amount), 0) AS tax,
                 COALESCE(sum(net) FILTER (WHERE tax_bucket = 'vatable'), 0) AS vatable,
                 COALESCE(sum(net) FILTER (WHERE tax_bucket = 'vat_exempt'), 0) AS exempt,
                 COALESCE(sum(net) FILTER (WHERE tax_bucket = 'zero_rated'), 0) AS zero,
                 COALESCE(sum(tax_amount) FILTER (WHERE tax_bucket = 'vatable'), 0) AS vat
            FROM sales.sale_return_lines WHERE tenant_id = v_tenant AND return_id = v_id) x
   WHERE r.tenant_id = v_tenant AND r.id = v_id RETURNING r.* INTO v_ret;
  IF v_ret.refund_total <= 0 THEN RAISE EXCEPTION 'a return needs at least one line'; END IF;

  FOR rf IN SELECT * FROM jsonb_array_elements(COALESCE(p -> 'refunds', '[]')) LOOP
    SELECT * INTO tt FROM sales.tender_types WHERE tenant_id = v_tenant AND id = (rf ->> 'tender_type_id')::uuid AND status = 'active';
    IF NOT FOUND THEN RAISE EXCEPTION 'refund tender not found'; END IF;
    v_ccy := COALESCE(rf ->> 'currency_code', tt.currency_code, s.currency_code);
    v_fx := CASE WHEN v_ccy = s.currency_code THEN 1
                 ELSE COALESCE(finance.rate_at(v_ccy, s.currency_code, 'pos_tender'), finance.rate_at(v_ccy, s.currency_code)) END;
    v_local := round((rf ->> 'amount')::numeric * v_fx, v_mu);
    v_paid := v_paid + v_local;
    INSERT INTO sales.sale_return_payments (tenant_id, return_id, tender_type_id, tender_kind, currency_code,
                                            amount, fx_rate, amount_local, reference, stored_value_account_id)
    VALUES (v_tenant, v_id, tt.id, tt.kind, v_ccy, (rf ->> 'amount')::numeric, v_fx, v_local, rf ->> 'reference',
            (rf ->> 'stored_value_account_id')::uuid);
    IF tt.kind = 'cash' THEN
      IF v_session.id IS NULL THEN RAISE EXCEPTION 'cash refunds need an open cash session'; END IF;
      INSERT INTO sales.cash_movements (tenant_id, cash_session_id, location_id, currency_code, movement_type,
                                        amount, source_doc_type, source_doc_id)
      VALUES (v_tenant, v_session.id, l.id, v_ccy, 'refund_cash', -(rf ->> 'amount')::numeric, 'sale_return', v_id);
    ELSIF tt.kind IN ('gift_card','store_credit') THEN
      PERFORM sales.hook_capture_stored_value(v_id, v_bd, NULL, 'refund_' || tt.kind, -v_local, rf);
    END IF;
  END LOOP;
  IF v_paid <> v_ret.refund_total THEN
    RAISE EXCEPTION 'refund tenders (%) must equal the refund total (%)', v_paid, v_ret.refund_total;
  END IF;

  IF t.id IS NOT NULL THEN
    UPDATE sales.terminal_fiscal_counters
       SET return_count = return_count + 1, return_amount = return_amount + v_ret.refund_total,
           last_return_no = v_doc_no, updated_at = now()
     WHERE tenant_id = v_tenant AND terminal_id = t.id;
  END IF;
  PERFORM app.emit_event('sale_return', v_id, 'sale.returned', jsonb_build_object(
    'return_id', v_id, 'sale_id', s.id, 'doc_no', v_doc_no, 'refund_total', v_ret.refund_total));
  PERFORM sales.hook_after_sale('sale.returned', s.id, s.business_date, v_id);
  PERFORM app.end_posting();
  RETURN jsonb_build_object('return_id', v_id, 'doc_no', v_doc_no, 'business_date', v_bd,
                            'refund_total', v_ret.refund_total, 'duplicate', false);
END $$;

-- --------------------------------------------------------------- sync_batch --
-- Upload of offline sales. Each sale is posted in its own subtransaction, so
-- one bad sale does not reject the batch. Re-sending a batch is a no-op.
CREATE FUNCTION sales.sync_batch(p_terminal_id uuid, p_batch_id uuid, p_sales jsonb)
RETURNS sales.terminal_sync_batches LANGUAGE plpgsql AS $$
DECLARE
  b sales.terminal_sync_batches%ROWTYPE; t org.terminals%ROWTYPE; s jsonb; r jsonb;
  v_acc integer := 0; v_dup integer := 0; v_rej integer := 0;
  v_errors jsonb := '[]'; v_results jsonb := '[]';
BEGIN
  SELECT * INTO b FROM sales.terminal_sync_batches
   WHERE tenant_id = app.current_tenant_id() AND terminal_id = p_terminal_id AND batch_id = p_batch_id;
  IF FOUND THEN RETURN b; END IF;
  SELECT * INTO t FROM org.terminals WHERE tenant_id = app.current_tenant_id() AND id = p_terminal_id;
  IF NOT FOUND THEN RAISE EXCEPTION 'terminal not found'; END IF;

  FOR s IN SELECT * FROM jsonb_array_elements(COALESCE(p_sales, '[]')) LOOP
    BEGIN
      r := sales.post_sale(s || jsonb_build_object('terminal_id', p_terminal_id, 'is_offline', true));
      IF (r ->> 'duplicate')::boolean THEN v_dup := v_dup + 1; ELSE v_acc := v_acc + 1; END IF;
      v_results := v_results || (jsonb_build_object('client_txn_id', s ->> 'client_txn_id', 'status',
                     CASE WHEN (r ->> 'duplicate')::boolean THEN 'duplicate' ELSE 'accepted' END) || r);
    EXCEPTION WHEN OTHERS THEN
      v_rej := v_rej + 1;
      v_errors := v_errors || jsonb_build_object('client_txn_id', s ->> 'client_txn_id', 'sqlstate', SQLSTATE, 'error', SQLERRM);
      v_results := v_results || jsonb_build_object('client_txn_id', s ->> 'client_txn_id', 'status', 'rejected', 'error', SQLERRM);
    END;
  END LOOP;

  UPDATE org.terminals SET last_sync_at = now(), last_seen_at = now()
   WHERE tenant_id = t.tenant_id AND id = t.id;
  INSERT INTO sales.terminal_sync_batches (tenant_id, terminal_id, location_id, batch_id, item_count,
                                           accepted, duplicates, rejected, errors, results)
  VALUES (t.tenant_id, t.id, t.location_id, p_batch_id, jsonb_array_length(COALESCE(p_sales, '[]')),
          v_acc, v_dup, v_rej, v_errors, v_results)
  RETURNING * INTO b;
  RETURN b;
END $$;

-- ------------------------------------------------------------- X / Z readings --
-- Z: once per terminal x business date, increments the Z counter.
-- X: any time for a cash session (business date of the session).
CREATE FUNCTION sales.generate_reading(p_type text, p_terminal_id uuid, p_business_date date, p_session_id uuid DEFAULT NULL)
RETURNS sales.fiscal_readings LANGUAGE plpgsql AS $$
DECLARE
  v_tenant uuid := app.current_tenant_id(); fr sales.fiscal_readings%ROWTYPE;
  c sales.terminal_fiscal_counters%ROWTYPE; v_loc uuid; v_ccy char(3); v_after_day numeric;
BEGIN
  IF p_type NOT IN ('x','z') THEN RAISE EXCEPTION 'reading type must be x or z'; END IF;
  IF p_type = 'x' AND p_session_id IS NULL THEN RAISE EXCEPTION 'an X reading needs a cash session'; END IF;
  SELECT location_id INTO v_loc FROM org.terminals WHERE tenant_id = v_tenant AND id = p_terminal_id;
  SELECT currency_code INTO v_ccy FROM org.locations WHERE tenant_id = v_tenant AND id = v_loc;

  IF p_type = 'z' THEN
    SELECT * INTO c FROM sales.terminal_fiscal_counters WHERE tenant_id = v_tenant AND terminal_id = p_terminal_id FOR UPDATE;
  ELSE
    SELECT * INTO c FROM sales.terminal_fiscal_counters WHERE tenant_id = v_tenant AND terminal_id = p_terminal_id;
  END IF;

  -- AGT before the day = AGT now minus everything posted for this and later days
  SELECT COALESCE(sum(total), 0) INTO v_after_day FROM sales.sales
   WHERE tenant_id = v_tenant AND terminal_id = p_terminal_id AND business_date >= p_business_date;

  WITH sl AS (
    SELECT * FROM sales.sales
     WHERE tenant_id = v_tenant AND terminal_id = p_terminal_id AND business_date = p_business_date
       AND (p_session_id IS NULL OR cash_session_id = p_session_id)),
  ok AS (SELECT * FROM sl WHERE status = 'completed'),
  rt AS (SELECT * FROM sales.sale_returns
          WHERE tenant_id = v_tenant AND terminal_id = p_terminal_id AND business_date = p_business_date
            AND (p_session_id IS NULL OR cash_session_id = p_session_id))
  INSERT INTO sales.fiscal_readings (tenant_id, reading_type, terminal_id, location_id, business_date, cash_session_id,
    reading_no, currency_code, beginning_invoice_no, ending_invoice_no, sales_count, gross_sales, discount_total,
    net_sales, vatable_sales, vat_exempt_sales, zero_rated_sales, vat_amount, void_count, void_amount,
    return_count, return_amount, discounts_by_type, tenders, agt_before, agt_after)
  SELECT v_tenant, p_type, p_terminal_id, v_loc, p_business_date, p_session_id,
    CASE WHEN p_type = 'z' THEN COALESCE(c.z_counter, 0) + 1 END, v_ccy,
    (SELECT min(doc_no) FROM sl), (SELECT max(doc_no) FROM sl),
    (SELECT count(*) FROM ok),
    (SELECT COALESCE(sum(subtotal), 0) FROM ok),
    (SELECT COALESCE(sum(discount_total), 0) FROM ok),
    (SELECT COALESCE(sum(total), 0) FROM ok),
    (SELECT COALESCE(sum(vatable_sales), 0) FROM ok),
    (SELECT COALESCE(sum(vat_exempt_sales), 0) FROM ok),
    (SELECT COALESCE(sum(zero_rated_sales), 0) FROM ok),
    (SELECT COALESCE(sum(vat_amount), 0) FROM ok),
    (SELECT count(*) FROM sl WHERE status = 'voided'),
    (SELECT COALESCE(sum(total), 0) FROM sl WHERE status = 'voided'),
    (SELECT count(*) FROM rt),
    (SELECT COALESCE(sum(refund_total), 0) FROM rt),
    COALESCE((SELECT jsonb_object_agg(code, amt) FROM (
       SELECT d.code, sum(d.amount) AS amt FROM sales.sale_line_discounts d
         JOIN ok ON ok.business_date = d.business_date AND ok.id = d.sale_id
        WHERE d.tenant_id = v_tenant GROUP BY d.code) q), '{}'),
    COALESCE((SELECT jsonb_object_agg(code, amt) FROM (
       SELECT tt.code::text AS code, sum(sp.amount_local - sp.change_given) AS amt FROM sales.sale_payments sp
         JOIN ok ON ok.business_date = sp.business_date AND ok.id = sp.sale_id
         JOIN sales.tender_types tt ON tt.tenant_id = sp.tenant_id AND tt.id = sp.tender_type_id
        WHERE sp.tenant_id = v_tenant GROUP BY tt.code) q), '{}'),
    COALESCE(c.accumulated_grand_total, 0) - v_after_day, COALESCE(c.accumulated_grand_total, 0)
  RETURNING * INTO fr;

  IF p_type = 'z' THEN
    UPDATE sales.terminal_fiscal_counters SET z_counter = z_counter + 1, last_z_at = now(), updated_at = now()
     WHERE tenant_id = v_tenant AND terminal_id = p_terminal_id;
  END IF;
  RETURN fr;
EXCEPTION WHEN unique_violation THEN
  RAISE EXCEPTION 'a Z reading already exists for this terminal and business date';
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS sales.generate_reading(text, uuid, date, uuid);
DROP FUNCTION IF EXISTS sales.sync_batch(uuid, uuid, jsonb);
DROP FUNCTION IF EXISTS sales.post_return(jsonb);
DROP FUNCTION IF EXISTS sales.void_sale(uuid, date, text);
DROP FUNCTION IF EXISTS sales.post_sale(jsonb);
DROP FUNCTION IF EXISTS sales.price_line(jsonb, org.locations, date, timestamptz, text, char, uuid, uuid, boolean, jsonb);
DROP FUNCTION IF EXISTS inventory.consume_variant(uuid, uuid, numeric, text, text, uuid, uuid, date, timestamptz, uuid, uuid, integer);
DROP FUNCTION IF EXISTS sales.hook_after_sale(text, uuid, date, uuid);
DROP FUNCTION IF EXISTS sales.hook_capture_stored_value(uuid, date, uuid, text, numeric, jsonb);
DROP FUNCTION IF EXISTS app.emit_event(text, uuid, text, jsonb);
DROP TABLE IF EXISTS integration.outbox_events CASCADE;
DROP SCHEMA IF EXISTS integration CASCADE;
