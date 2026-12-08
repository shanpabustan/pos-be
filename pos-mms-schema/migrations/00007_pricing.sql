-- +goose Up
-- =============================================================================
-- 00007 PRICING — price lists with org-tree inheritance, discount types with
-- tax effects (SC/PWD etc. as data), promotions, coupons.
-- Resolution order at the till: price list -> promotions -> manual/special
-- discounts. The resolved values are SNAPSHOTTED onto sale lines (phase 3).
-- =============================================================================

-- -------------------------------------------------------------- price lists --
CREATE TABLE pricing.price_lists (
  tenant_id           uuid         NOT NULL REFERENCES platform.tenants (id),
  id                  uuid         NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id   uuid         NOT NULL,
  code                citext       NOT NULL,
  name                text         NOT NULL,
  list_type           text         NOT NULL DEFAULT 'retail'
                      CHECK (list_type IN ('retail','wholesale','member','staff','channel','promo')),
  currency_code       char(3)      NOT NULL REFERENCES ref.currencies (code),
  prices_include_tax  boolean      NOT NULL DEFAULT true,     -- PH retail: VAT-inclusive shelf prices
  valid_from          timestamptz,
  valid_to            timestamptz,
  status              text         NOT NULL DEFAULT 'active' CHECK (status IN ('draft','active','archived')),
  created_at          timestamptz  NOT NULL DEFAULT now(),
  updated_at          timestamptz  NOT NULL DEFAULT now(),
  created_by          uuid         DEFAULT app.current_user_id(),
  updated_by          uuid,
  version             integer      NOT NULL DEFAULT 1,
  change_seq          bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_from IS NULL OR valid_to > valid_from)
);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON pricing.price_lists
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('pricing.price', 'create');
SELECT app.register_table('pricing.price_lists');

-- Where a list applies. Nearest node wins, then priority. customer_group_id
-- references crm.customer_groups (FK added when crm lands in phase 4).
CREATE TABLE pricing.price_list_assignments (
  tenant_id          uuid         NOT NULL,
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  price_list_id      uuid         NOT NULL,
  org_unit_id        uuid         NOT NULL,
  channel            text         NOT NULL DEFAULT 'any'
                     CHECK (channel IN ('any','pos','ecommerce','marketplace','delivery','b2b')),
  customer_group_id  uuid,
  priority           integer      NOT NULL DEFAULT 0,
  valid_from         timestamptz,
  valid_to           timestamptz,
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE NULLS NOT DISTINCT (tenant_id, price_list_id, org_unit_id, channel, customer_group_id),
  FOREIGN KEY (tenant_id, price_list_id) REFERENCES pricing.price_lists (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, org_unit_id)   REFERENCES org.org_units (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_from IS NULL OR valid_to > valid_from)
);
CREATE INDEX ix_pla_org_unit ON pricing.price_list_assignments (tenant_id, org_unit_id);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF org_unit_id ON pricing.price_list_assignments
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('pricing.price', 'override', 'org_unit_id');
SELECT app.register_table('pricing.price_list_assignments');

-- Dated prices with quantity tiers. History is kept: close valid_to and insert
-- a new row instead of updating the price in place.
CREATE TABLE pricing.price_list_items (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  price_list_id  uuid           NOT NULL,
  variant_id     uuid           NOT NULL,
  uom_id         uuid           NOT NULL,
  min_qty        numeric(18,4)  NOT NULL DEFAULT 1 CHECK (min_qty > 0),
  price          numeric(19,4)  NOT NULL CHECK (price >= 0),
  valid_from     timestamptz    NOT NULL DEFAULT now(),
  valid_to       timestamptz,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  updated_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer        NOT NULL DEFAULT 1,
  change_seq     bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, price_list_id) REFERENCES pricing.price_lists (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id)    REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, uom_id)        REFERENCES catalog.uoms (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_to > valid_from),
  EXCLUDE USING gist (tenant_id WITH =, price_list_id WITH =, variant_id WITH =, uom_id WITH =,
                      min_qty WITH =, tstzrange(valid_from, valid_to, '[)') WITH &&)
);
CREATE INDEX ix_pli_lookup ON pricing.price_list_items (tenant_id, variant_id, price_list_id);
CREATE INDEX ix_pli_sync   ON pricing.price_list_items (tenant_id, change_seq);
SELECT app.register_table('pricing.price_list_items');

-- Modifier prices per price list (multi-currency / regional add-on pricing).
CREATE TABLE pricing.modifier_option_prices (
  tenant_id           uuid           NOT NULL,
  id                  uuid           NOT NULL DEFAULT uuidv7(),
  price_list_id       uuid           NOT NULL,
  modifier_option_id  uuid           NOT NULL,
  price_delta         numeric(19,4)  NOT NULL,
  created_at          timestamptz    NOT NULL DEFAULT now(),
  updated_at          timestamptz    NOT NULL DEFAULT now(),
  created_by          uuid           DEFAULT app.current_user_id(),
  updated_by          uuid,
  version             integer        NOT NULL DEFAULT 1,
  change_seq          bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, price_list_id, modifier_option_id),
  FOREIGN KEY (tenant_id, price_list_id)      REFERENCES pricing.price_lists (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, modifier_option_id) REFERENCES catalog.modifier_options (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('pricing.modifier_option_prices');

-- +goose StatementBegin
-- Resolve the unit price of a variant at a location.
--   1. candidate lists = assignments on the location's ancestor-or-self nodes
--   2. if a 'pricing.price' policy disabled overrides at depth D, ignore
--      assignments deeper than D (franchisee cannot undercut a locked HQ price)
--   3. rank: customer-group specific > nearest node > priority > highest tier
CREATE FUNCTION pricing.resolve_price(
  p_location_id       uuid,
  p_variant_id        uuid,
  p_uom_id            uuid,
  p_qty               numeric     DEFAULT 1,
  p_channel           text        DEFAULT 'pos',
  p_customer_group_id uuid        DEFAULT NULL,
  p_currency          char(3)     DEFAULT NULL,
  p_at                timestamptz DEFAULT now())
RETURNS TABLE (price_list_id uuid, price_list_item_id uuid, unit_price numeric,
               currency_code char(3), prices_include_tax boolean, assigned_org_unit_id uuid)
LANGUAGE sql STABLE AS $$
  WITH loc AS (
    SELECT l.org_unit_id, l.currency_code, ou.path
      FROM org.locations l
      JOIN org.org_units ou ON ou.tenant_id = l.tenant_id AND ou.id = l.org_unit_id
     WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id),
  pol AS (
    SELECT ep.lock_depth FROM loc, org.effective_policy(loc.org_unit_id, 'pricing.price') ep)
  SELECT pl.id, i.id, i.price, pl.currency_code, pl.prices_include_tax, a.org_unit_id
    FROM loc, pol
    JOIN pricing.price_list_assignments a ON a.tenant_id = app.current_tenant_id()
    JOIN org.org_units aou ON aou.tenant_id = a.tenant_id AND aou.id = a.org_unit_id
    JOIN pricing.price_lists pl ON pl.tenant_id = a.tenant_id AND pl.id = a.price_list_id
    JOIN pricing.price_list_items i ON i.tenant_id = pl.tenant_id AND i.price_list_id = pl.id
   WHERE aou.path @> loc.path
     AND (pol.lock_depth IS NULL OR aou.depth <= pol.lock_depth)
     AND a.channel IN (p_channel, 'any')
     AND (a.customer_group_id IS NULL OR a.customer_group_id = p_customer_group_id)
     AND (a.valid_from IS NULL OR a.valid_from <= p_at) AND (a.valid_to IS NULL OR a.valid_to > p_at)
     AND pl.status = 'active'
     AND (pl.valid_from IS NULL OR pl.valid_from <= p_at) AND (pl.valid_to IS NULL OR pl.valid_to > p_at)
     AND pl.currency_code = COALESCE(p_currency, loc.currency_code)
     AND i.variant_id = p_variant_id AND i.uom_id = p_uom_id AND i.min_qty <= p_qty
     AND i.valid_from <= p_at AND (i.valid_to IS NULL OR i.valid_to > p_at)
   ORDER BY (a.customer_group_id IS NOT NULL) DESC, aou.depth DESC, a.priority DESC, i.min_qty DESC
   LIMIT 1
$$;
-- +goose StatementEnd

-- ----------------------------------------------------------- discount types --
-- Statutory and commercial discounts as configuration, not code.
-- PH examples:
--   SC  : 20% on VAT-exclusive price, VAT-exempt, capture OSCA ID + name
--   PWD : 20% on VAT-exclusive price, VAT-exempt, capture PWD ID + name
--   NAAC/MOV/SOLO_PARENT : per current regulations, configured per tenant
CREATE TABLE pricing.discount_types (
  tenant_id            uuid           NOT NULL REFERENCES platform.tenants (id),
  id                   uuid           NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id    uuid           NOT NULL,
  code                 citext         NOT NULL,
  name                 text           NOT NULL,
  scope                text           NOT NULL DEFAULT 'line' CHECK (scope IN ('line','order')),
  calc_method          text           NOT NULL CHECK (calc_method IN ('percent','amount','fixed_price')),
  default_value        numeric(19,4),
  max_value            numeric(19,4),
  base                 text           NOT NULL DEFAULT 'price_incl_tax'
                       CHECK (base IN ('price_incl_tax','price_excl_tax')),
  tax_effect           text           NOT NULL DEFAULT 'none'
                       CHECK (tax_effect IN ('none','vat_exempt','zero_rated')),
  is_statutory         boolean        NOT NULL DEFAULT false,
  is_stackable         boolean        NOT NULL DEFAULT false,
  excludes_promotions  boolean        NOT NULL DEFAULT false,  -- "whichever is higher" rules
  requires_approval    boolean        NOT NULL DEFAULT false,
  required_permission  text           REFERENCES iam.permissions (code),
  capture_fields       jsonb          NOT NULL DEFAULT '[]',   -- [{"key":"id_no","label":"OSCA ID","required":true}]
  eligible_categories  uuid[],                                 -- NULL = all
  fiscal_profile_id    uuid,
  status               text           NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at           timestamptz    NOT NULL DEFAULT now(),
  updated_at           timestamptz    NOT NULL DEFAULT now(),
  created_by           uuid           DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer        NOT NULL DEFAULT 1,
  change_seq           bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id),
  FOREIGN KEY (tenant_id, fiscal_profile_id) REFERENCES tax.fiscal_profiles (tenant_id, id),
  CHECK (calc_method <> 'percent' OR default_value IS NULL OR default_value BETWEEN 0 AND 100)
);
SELECT app.register_table('pricing.discount_types');

-- --------------------------------------------------------------- promotions --
-- Structured header + targets; the evaluation-specific bits (thresholds,
-- reward tiers) live in jsonb so new promo mechanics need no migration.
--   buy_x_get_y : conditions {"buy_qty":2} rewards {"get_qty":1,"percent_off":100}
--   spend_threshold : conditions {"min_subtotal":1000} rewards {"amount_off":100}
CREATE TABLE pricing.promotions (
  tenant_id              uuid           NOT NULL REFERENCES platform.tenants (id),
  id                     uuid           NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id      uuid           NOT NULL,
  code                   citext         NOT NULL,
  name                   text           NOT NULL,
  receipt_label          text,
  promo_type             text           NOT NULL
                         CHECK (promo_type IN ('percent_off','amount_off','fixed_price','buy_x_get_y',
                                               'bundle_price','spend_threshold','free_item')),
  conditions             jsonb          NOT NULL DEFAULT '{}',
  rewards                jsonb          NOT NULL DEFAULT '{}',
  currency_code          char(3)        REFERENCES ref.currencies (code), -- for amount-based promos
  priority               integer        NOT NULL DEFAULT 0,
  is_stackable           boolean        NOT NULL DEFAULT false,
  exclusive_group        text,                                -- at most one promo per group applies
  requires_coupon        boolean        NOT NULL DEFAULT false,
  starts_at              timestamptz    NOT NULL,
  ends_at                timestamptz,
  schedule               jsonb,                               -- {"days":[1,2,3],"from":"14:00","to":"17:00"}
  max_redemptions        integer,
  max_per_customer       integer,
  status                 text           NOT NULL DEFAULT 'draft'
                         CHECK (status IN ('draft','scheduled','active','paused','ended','archived')),
  created_at             timestamptz    NOT NULL DEFAULT now(),
  updated_at             timestamptz    NOT NULL DEFAULT now(),
  created_by             uuid           DEFAULT app.current_user_id(),
  updated_by             uuid,
  version                integer        NOT NULL DEFAULT 1,
  change_seq             bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id),
  CHECK (ends_at IS NULL OR ends_at > starts_at)
);
CREATE INDEX ix_promotions_active ON pricing.promotions (tenant_id, status, starts_at, ends_at);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON pricing.promotions
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('pricing.promotion', 'create');
SELECT app.register_table('pricing.promotions');

CREATE TABLE pricing.promotion_targets (
  tenant_id     uuid           NOT NULL,
  id            uuid           NOT NULL DEFAULT uuidv7(),
  promotion_id  uuid           NOT NULL,
  target_role   text           NOT NULL DEFAULT 'both' CHECK (target_role IN ('qualifier','reward','both')),
  target_type   text           NOT NULL CHECK (target_type IN ('all','variant','product','category','brand','tag')),
  target_id     uuid,                                          -- NULL for 'all' / 'tag'
  target_tag    text,
  min_qty       numeric(18,4),
  is_excluded   boolean        NOT NULL DEFAULT false,
  created_at    timestamptz    NOT NULL DEFAULT now(),
  created_by    uuid           DEFAULT app.current_user_id(),
  change_seq    bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, promotion_id) REFERENCES pricing.promotions (tenant_id, id) ON DELETE CASCADE,
  CHECK ((target_type = 'all' AND target_id IS NULL AND target_tag IS NULL)
      OR (target_type = 'tag' AND target_tag IS NOT NULL AND target_id IS NULL)
      OR (target_type NOT IN ('all','tag') AND target_id IS NOT NULL))
);
CREATE INDEX ix_promotion_targets_lookup ON pricing.promotion_targets (tenant_id, target_type, target_id);
SELECT app.register_table('pricing.promotion_targets');

CREATE TABLE pricing.promotion_assignments (
  tenant_id          uuid         NOT NULL,
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  promotion_id       uuid         NOT NULL,
  org_unit_id        uuid         NOT NULL,
  channel            text         NOT NULL DEFAULT 'any'
                     CHECK (channel IN ('any','pos','ecommerce','marketplace','delivery','b2b')),
  customer_group_id  uuid,
  created_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE NULLS NOT DISTINCT (tenant_id, promotion_id, org_unit_id, channel, customer_group_id),
  FOREIGN KEY (tenant_id, promotion_id) REFERENCES pricing.promotions (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, org_unit_id)  REFERENCES org.org_units (tenant_id, id)
);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF org_unit_id ON pricing.promotion_assignments
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('pricing.promotion', 'override', 'org_unit_id');
SELECT app.register_table('pricing.promotion_assignments');

-- Redemption COUNTS are derived from sales (phase 3 ledger), not kept here,
-- to avoid a hot counter row during flash promos.
CREATE TABLE pricing.coupons (
  tenant_id      uuid         NOT NULL,
  id             uuid         NOT NULL DEFAULT uuidv7(),
  promotion_id   uuid         NOT NULL,
  code           citext       NOT NULL,
  max_uses       integer,
  valid_from     timestamptz,
  valid_to       timestamptz,
  issued_to_customer_id uuid,                                   -- FK when crm lands
  status         text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','void','exhausted')),
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, promotion_id) REFERENCES pricing.promotions (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('pricing.coupons');

-- +goose Down
DROP TABLE IF EXISTS pricing.coupons, pricing.promotion_assignments, pricing.promotion_targets,
  pricing.promotions, pricing.discount_types CASCADE;
DROP FUNCTION IF EXISTS pricing.resolve_price(uuid, uuid, uuid, numeric, text, uuid, char, timestamptz);
DROP TABLE IF EXISTS pricing.modifier_option_prices, pricing.price_list_items,
  pricing.price_list_assignments, pricing.price_lists CASCADE;
