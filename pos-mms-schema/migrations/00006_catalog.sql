-- +goose Up
-- =============================================================================
-- 00006 CATALOG — shared by POS and MMS
-- product (merchandising parent) -> product_variants (the SKU everything else
-- references) -> barcodes / UoMs. Industry-agnostic via product_type +
-- inventory_mode; F&B via modifiers & recipes; kits via bundle components.
-- Master data is OWNED by an org node and inherited by its subtree; lower
-- nodes customise through catalog.assortments (subject to org policies).
-- =============================================================================

-- --------------------------------------------------------- units of measure --
CREATE TABLE catalog.uoms (
  tenant_id    uuid         NOT NULL REFERENCES platform.tenants (id),
  id           uuid         NOT NULL DEFAULT uuidv7(),
  code         citext       NOT NULL,                        -- PCS, KG, G, L, ML, BOX, CASE
  name         text         NOT NULL,
  uom_class    text         NOT NULL CHECK (uom_class IN ('count','weight','volume','length','area','time')),
  decimals     smallint     NOT NULL DEFAULT 0 CHECK (decimals BETWEEN 0 AND 4),
  -- factor to the class's canonical unit (g for weight, ml for volume ...);
  -- lets KG<->G convert generically. NULL for packaging units (BOX/CASE).
  class_factor numeric(18,6),
  i18n         jsonb        NOT NULL DEFAULT '{}',
  created_at   timestamptz  NOT NULL DEFAULT now(),
  updated_at   timestamptz  NOT NULL DEFAULT now(),
  created_by   uuid         DEFAULT app.current_user_id(),
  updated_by   uuid,
  version      integer      NOT NULL DEFAULT 1,
  change_seq   bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
SELECT app.register_table('catalog.uoms');

-- --------------------------------------------------------------- categories --
CREATE TABLE catalog.categories (
  tenant_id          uuid         NOT NULL REFERENCES platform.tenants (id),
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id  uuid         NOT NULL,
  parent_id          uuid,
  code               citext       NOT NULL,
  name               text         NOT NULL,
  i18n               jsonb        NOT NULL DEFAULT '{}',     -- {"name":{"fil":"Inumin"}}
  path               ltree        NOT NULL,                  -- set by trigger
  depth              integer      GENERATED ALWAYS AS (nlevel(path)) STORED,
  sort_order         integer      NOT NULL DEFAULT 0,
  status             text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, parent_id)         REFERENCES catalog.categories (tenant_id, id),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id)
);
CREATE INDEX ix_categories_path   ON catalog.categories USING gist (path);
CREATE INDEX ix_categories_parent ON catalog.categories (tenant_id, parent_id);
CREATE TRIGGER trg_tree_path BEFORE INSERT OR UPDATE OF parent_id ON catalog.categories
  FOR EACH ROW EXECUTE FUNCTION app.tg_tree_path();
CREATE TRIGGER trg_tree_cascade AFTER UPDATE OF parent_id ON catalog.categories
  FOR EACH ROW EXECUTE FUNCTION app.tg_tree_cascade();
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON catalog.categories
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('catalog.category', 'create');
SELECT app.register_table('catalog.categories');

-- ------------------------------------------------------------------- brands --
CREATE TABLE catalog.brands (
  tenant_id          uuid         NOT NULL REFERENCES platform.tenants (id),
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id  uuid         NOT NULL,
  code               citext       NOT NULL,
  name               text         NOT NULL,
  status             text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id)
);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON catalog.brands
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('catalog.brand', 'create');
SELECT app.register_table('catalog.brands');

-- --------------------------------------------------- attributes (variant axes) --
CREATE TABLE catalog.attributes (
  tenant_id        uuid         NOT NULL REFERENCES platform.tenants (id),
  id               uuid         NOT NULL DEFAULT uuidv7(),
  code             citext       NOT NULL,                     -- color, size, flavor
  name             text         NOT NULL,
  data_type        text         NOT NULL DEFAULT 'option'
                   CHECK (data_type IN ('option','text','number','boolean','date')),
  is_variant_axis  boolean      NOT NULL DEFAULT false,
  i18n             jsonb        NOT NULL DEFAULT '{}',
  created_at       timestamptz  NOT NULL DEFAULT now(),
  updated_at       timestamptz  NOT NULL DEFAULT now(),
  created_by       uuid         DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer      NOT NULL DEFAULT 1,
  change_seq       bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
SELECT app.register_table('catalog.attributes');

CREATE TABLE catalog.attribute_options (
  tenant_id     uuid         NOT NULL,
  id            uuid         NOT NULL DEFAULT uuidv7(),
  attribute_id  uuid         NOT NULL,
  code          citext       NOT NULL,
  value         text         NOT NULL,
  i18n          jsonb        NOT NULL DEFAULT '{}',
  sort_order    integer      NOT NULL DEFAULT 0,
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  change_seq    bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, attribute_id, code),
  FOREIGN KEY (tenant_id, attribute_id) REFERENCES catalog.attributes (tenant_id, id) ON DELETE CASCADE
);
SELECT app.register_table('catalog.attribute_options');

-- ----------------------------------------------------------------- products --
-- product_type     : what it is commercially
-- inventory_mode   : how selling it affects stock
--     stocked    -> deduct the variant itself
--     components -> deduct bundle components (kits/combos)
--     recipe     -> deduct recipe ingredients (made-to-order F&B)
--     none       -> no stock effect (services, fees, gift cards)
-- tracking_mode    : none | lot (expiry/FEFO) | serial
CREATE TABLE catalog.products (
  tenant_id          uuid         NOT NULL REFERENCES platform.tenants (id),
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id  uuid         NOT NULL,
  code               citext       NOT NULL,                  -- merchandise / style code
  name               text         NOT NULL,
  short_name         text,                                   -- receipt / button label
  description        text,
  i18n               jsonb        NOT NULL DEFAULT '{}',
  category_id        uuid,
  brand_id           uuid,
  product_type       text         NOT NULL DEFAULT 'standard'
                     CHECK (product_type IN ('standard','service','bundle','modifier','recipe',
                                             'gift_card','fee','deposit')),
  inventory_mode     text         NOT NULL DEFAULT 'stocked'
                     CHECK (inventory_mode IN ('stocked','components','recipe','none')),
  tracking_mode      text         NOT NULL DEFAULT 'none'
                     CHECK (tracking_mode IN ('none','lot','serial')),
  base_uom_id        uuid         NOT NULL,
  tax_category_id    uuid         NOT NULL,
  is_weighed         boolean      NOT NULL DEFAULT false,    -- scale item
  is_sellable        boolean      NOT NULL DEFAULT true,
  is_purchasable     boolean      NOT NULL DEFAULT true,
  is_returnable      boolean      NOT NULL DEFAULT true,
  allow_price_override boolean    NOT NULL DEFAULT false,
  age_restricted_min smallint,                               -- alcohol / tobacco
  shelf_life_days    integer,                                -- default expiry for lots
  has_variants       boolean      NOT NULL DEFAULT false,
  attributes         jsonb        NOT NULL DEFAULT '{}',     -- non-axis attributes
  tags               text[]       NOT NULL DEFAULT '{}',
  status             text         NOT NULL DEFAULT 'active'
                     CHECK (status IN ('draft','active','discontinued','archived')),
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id),
  FOREIGN KEY (tenant_id, category_id)       REFERENCES catalog.categories (tenant_id, id),
  FOREIGN KEY (tenant_id, brand_id)          REFERENCES catalog.brands (tenant_id, id),
  FOREIGN KEY (tenant_id, base_uom_id)       REFERENCES catalog.uoms (tenant_id, id),
  FOREIGN KEY (tenant_id, tax_category_id)   REFERENCES tax.tax_categories (tenant_id, id),
  CONSTRAINT ck_products_tracking_needs_stock
    CHECK (tracking_mode = 'none' OR inventory_mode = 'stocked'),
  CONSTRAINT ck_products_bundle_mode
    CHECK (product_type <> 'bundle' OR inventory_mode = 'components'),
  CONSTRAINT ck_products_nonstock_types
    CHECK (product_type NOT IN ('service','fee','gift_card','deposit') OR inventory_mode = 'none')
);
CREATE INDEX ix_products_category ON catalog.products (tenant_id, category_id);
CREATE INDEX ix_products_brand    ON catalog.products (tenant_id, brand_id);
CREATE INDEX ix_products_owner    ON catalog.products (tenant_id, owner_org_unit_id);
CREATE INDEX ix_products_tags     ON catalog.products USING gin (tags);
CREATE INDEX ix_products_sync     ON catalog.products (tenant_id, change_seq);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON catalog.products
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('catalog.product', 'create');
SELECT app.register_table('catalog.products');

-- ------------------------------------------------------------ product_variants --
-- THE SKU. Inventory, pricing, sales and purchasing all reference variant_id.
-- Products without variants still get exactly one (is_default) variant.
CREATE TABLE catalog.product_variants (
  tenant_id      uuid         NOT NULL,
  id             uuid         NOT NULL DEFAULT uuidv7(),
  product_id     uuid         NOT NULL,
  sku            citext       NOT NULL,
  name           text,                                       -- NULL => product name + axes
  variant_label  text,                                       -- "Red / M"
  i18n           jsonb        NOT NULL DEFAULT '{}',
  is_default     boolean      NOT NULL DEFAULT false,
  weight_g       numeric(12,3),
  dimensions     jsonb,                                      -- {"l":10,"w":5,"h":2,"unit":"cm"}
  attributes     jsonb        NOT NULL DEFAULT '{}',
  sort_order     integer      NOT NULL DEFAULT 0,
  status         text         NOT NULL DEFAULT 'active'
                 CHECK (status IN ('draft','active','discontinued','archived')),
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer      NOT NULL DEFAULT 1,
  change_seq     bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, sku),
  FOREIGN KEY (tenant_id, product_id) REFERENCES catalog.products (tenant_id, id)
);
CREATE INDEX ix_variants_product ON catalog.product_variants (tenant_id, product_id);
CREATE UNIQUE INDEX uq_variants_one_default ON catalog.product_variants (tenant_id, product_id) WHERE is_default;
CREATE INDEX ix_variants_sync ON catalog.product_variants (tenant_id, change_seq);
SELECT app.register_table('catalog.product_variants');

CREATE TABLE catalog.variant_option_values (
  tenant_id     uuid  NOT NULL,
  variant_id    uuid  NOT NULL,
  attribute_id  uuid  NOT NULL,
  option_id     uuid  NOT NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, variant_id, attribute_id),
  FOREIGN KEY (tenant_id, variant_id)   REFERENCES catalog.product_variants (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, attribute_id) REFERENCES catalog.attributes (tenant_id, id),
  FOREIGN KEY (tenant_id, option_id)    REFERENCES catalog.attribute_options (tenant_id, id)
);
SELECT app.register_table('catalog.variant_option_values');

-- -------------------------------------------------------------- product_uoms --
-- Product-specific packaging: 1 CASE = 24 PCS for THIS product.
CREATE TABLE catalog.product_uoms (
  tenant_id            uuid           NOT NULL,
  id                   uuid           NOT NULL DEFAULT uuidv7(),
  product_id           uuid           NOT NULL,
  uom_id               uuid           NOT NULL,
  factor_to_base       numeric(18,6)  NOT NULL CHECK (factor_to_base > 0),
  is_sales_uom         boolean        NOT NULL DEFAULT true,
  is_purchase_uom      boolean        NOT NULL DEFAULT true,
  is_default_sales     boolean        NOT NULL DEFAULT false,
  is_default_purchase  boolean        NOT NULL DEFAULT false,
  created_at           timestamptz    NOT NULL DEFAULT now(),
  updated_at           timestamptz    NOT NULL DEFAULT now(),
  created_by           uuid           DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer        NOT NULL DEFAULT 1,
  change_seq           bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, product_id, uom_id),
  FOREIGN KEY (tenant_id, product_id) REFERENCES catalog.products (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, uom_id)     REFERENCES catalog.uoms (tenant_id, id)
);
CREATE UNIQUE INDEX uq_product_uoms_default_sales    ON catalog.product_uoms (tenant_id, product_id) WHERE is_default_sales;
CREATE UNIQUE INDEX uq_product_uoms_default_purchase ON catalog.product_uoms (tenant_id, product_id) WHERE is_default_purchase;
SELECT app.register_table('catalog.product_uoms');

-- ------------------------------------------------------------------ barcodes --
CREATE TABLE catalog.barcodes (
  tenant_id     uuid         NOT NULL,
  id            uuid         NOT NULL DEFAULT uuidv7(),
  variant_id    uuid         NOT NULL,
  uom_id        uuid,                                        -- NULL => base uom; CASE barcode sells 24
  barcode       text         NOT NULL,
  barcode_type  text         NOT NULL DEFAULT 'EAN13'
                CHECK (barcode_type IN ('EAN13','EAN8','UPCA','UPCE','CODE128','QR','PLU','INTERNAL')),
  is_primary    boolean      NOT NULL DEFAULT false,
  created_at    timestamptz  NOT NULL DEFAULT now(),
  updated_at    timestamptz  NOT NULL DEFAULT now(),
  created_by    uuid         DEFAULT app.current_user_id(),
  updated_by    uuid,
  version       integer      NOT NULL DEFAULT 1,
  change_seq    bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, barcode),
  FOREIGN KEY (tenant_id, variant_id) REFERENCES catalog.product_variants (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, uom_id)     REFERENCES catalog.uoms (tenant_id, id)
);
CREATE INDEX ix_barcodes_variant ON catalog.barcodes (tenant_id, variant_id);
SELECT app.register_table('catalog.barcodes');

-- Weight/price-embedded scale labels, e.g. prefix '21', 5-digit PLU, 5-digit grams.
CREATE TABLE catalog.scale_barcode_formats (
  tenant_id       uuid         NOT NULL REFERENCES platform.tenants (id),
  id              uuid         NOT NULL DEFAULT uuidv7(),
  prefix          text         NOT NULL CHECK (prefix ~ '^[0-9]{1,3}$'),
  item_code_len   smallint     NOT NULL,
  value_len       smallint     NOT NULL,
  value_type      text         NOT NULL CHECK (value_type IN ('weight','price','quantity')),
  value_decimals  smallint     NOT NULL DEFAULT 3,
  has_check_digit boolean      NOT NULL DEFAULT true,
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  change_seq      bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, prefix)
);
SELECT app.register_table('catalog.scale_barcode_formats');

-- ----------------------------------------------------------- bundles / kits --
CREATE TABLE catalog.bundle_components (
  tenant_id             uuid           NOT NULL,
  id                    uuid           NOT NULL DEFAULT uuidv7(),
  bundle_variant_id     uuid           NOT NULL,
  component_variant_id  uuid           NOT NULL,
  uom_id                uuid           NOT NULL,
  qty                   numeric(18,4)  NOT NULL CHECK (qty > 0),
  is_optional           boolean        NOT NULL DEFAULT false,
  revenue_share_pct     numeric(7,4)   CHECK (revenue_share_pct BETWEEN 0 AND 100), -- for revenue allocation
  sort_order            integer        NOT NULL DEFAULT 0,
  created_at            timestamptz    NOT NULL DEFAULT now(),
  updated_at            timestamptz    NOT NULL DEFAULT now(),
  created_by            uuid           DEFAULT app.current_user_id(),
  updated_by            uuid,
  version               integer        NOT NULL DEFAULT 1,
  change_seq            bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, bundle_variant_id, component_variant_id),
  FOREIGN KEY (tenant_id, bundle_variant_id)    REFERENCES catalog.product_variants (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, component_variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, uom_id)               REFERENCES catalog.uoms (tenant_id, id),
  CHECK (bundle_variant_id <> component_variant_id)
);
SELECT app.register_table('catalog.bundle_components');

-- ------------------------------------------------------------------ recipes --
-- Versioned BOM: selling 1 "Burger" deducts bun, patty, cheese... Old versions
-- are kept so historical COGS stays explainable.
CREATE TABLE catalog.recipes (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  variant_id     uuid           NOT NULL,
  version_no     integer        NOT NULL DEFAULT 1,
  yield_qty      numeric(18,4)  NOT NULL DEFAULT 1 CHECK (yield_qty > 0),
  yield_uom_id   uuid           NOT NULL,
  valid_from     timestamptz    NOT NULL DEFAULT now(),
  valid_to       timestamptz,
  notes          text,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  updated_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer        NOT NULL DEFAULT 1,
  change_seq     bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, variant_id, version_no),
  FOREIGN KEY (tenant_id, variant_id)   REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, yield_uom_id) REFERENCES catalog.uoms (tenant_id, id),
  CHECK (valid_to IS NULL OR valid_to > valid_from),
  EXCLUDE USING gist (tenant_id WITH =, variant_id WITH =,
                      tstzrange(valid_from, valid_to, '[)') WITH &&)
);
SELECT app.register_table('catalog.recipes');

CREATE TABLE catalog.recipe_components (
  tenant_id             uuid           NOT NULL,
  id                    uuid           NOT NULL DEFAULT uuidv7(),
  recipe_id             uuid           NOT NULL,
  component_variant_id  uuid           NOT NULL,
  qty                   numeric(18,4)  NOT NULL CHECK (qty > 0),
  uom_id                uuid           NOT NULL,
  waste_pct             numeric(7,4)   NOT NULL DEFAULT 0 CHECK (waste_pct BETWEEN 0 AND 100),
  created_at            timestamptz    NOT NULL DEFAULT now(),
  updated_at            timestamptz    NOT NULL DEFAULT now(),
  created_by            uuid           DEFAULT app.current_user_id(),
  updated_by            uuid,
  version               integer        NOT NULL DEFAULT 1,
  change_seq            bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, recipe_id, component_variant_id),
  FOREIGN KEY (tenant_id, recipe_id)            REFERENCES catalog.recipes (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, component_variant_id) REFERENCES catalog.product_variants (tenant_id, id),
  FOREIGN KEY (tenant_id, uom_id)               REFERENCES catalog.uoms (tenant_id, id)
);
SELECT app.register_table('catalog.recipe_components');

-- ---------------------------------------------------------------- modifiers --
-- "Choose sugar level (1)", "Add-ons (0..3)". An option may point at a
-- variant (add-on that has stock/recipe) or be a pure price delta.
CREATE TABLE catalog.modifier_groups (
  tenant_id          uuid         NOT NULL REFERENCES platform.tenants (id),
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  owner_org_unit_id  uuid         NOT NULL,
  code               citext       NOT NULL,
  name               text         NOT NULL,
  i18n               jsonb        NOT NULL DEFAULT '{}',
  min_select         smallint     NOT NULL DEFAULT 0 CHECK (min_select >= 0),
  max_select         smallint     CHECK (max_select IS NULL OR max_select >= 1),
  allow_repeat       boolean      NOT NULL DEFAULT false,    -- same option more than once
  status             text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, owner_org_unit_id) REFERENCES org.org_units (tenant_id, id),
  CHECK (max_select IS NULL OR max_select >= min_select)
);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE OF owner_org_unit_id ON catalog.modifier_groups
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('catalog.modifier', 'create');
SELECT app.register_table('catalog.modifier_groups');

CREATE TABLE catalog.modifier_options (
  tenant_id          uuid           NOT NULL,
  id                 uuid           NOT NULL DEFAULT uuidv7(),
  modifier_group_id  uuid           NOT NULL,
  code               citext         NOT NULL,
  name               text           NOT NULL,
  i18n               jsonb          NOT NULL DEFAULT '{}',
  variant_id         uuid,                                   -- stock/recipe-bearing add-on
  qty                numeric(18,4)  NOT NULL DEFAULT 1 CHECK (qty > 0),
  price_delta        numeric(19,4)  NOT NULL DEFAULT 0,      -- in price list currency; see pricing for overrides
  is_default         boolean        NOT NULL DEFAULT false,
  sort_order         integer        NOT NULL DEFAULT 0,
  status             text           NOT NULL DEFAULT 'active' CHECK (status IN ('active','archived')),
  created_at         timestamptz    NOT NULL DEFAULT now(),
  updated_at         timestamptz    NOT NULL DEFAULT now(),
  created_by         uuid           DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer        NOT NULL DEFAULT 1,
  change_seq         bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, modifier_group_id, code),
  FOREIGN KEY (tenant_id, modifier_group_id) REFERENCES catalog.modifier_groups (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, variant_id)        REFERENCES catalog.product_variants (tenant_id, id)
);
SELECT app.register_table('catalog.modifier_options');

CREATE TABLE catalog.product_modifier_groups (
  tenant_id          uuid      NOT NULL,
  product_id         uuid      NOT NULL,
  modifier_group_id  uuid      NOT NULL,
  min_select         smallint,                               -- per-product override of the group rule
  max_select         smallint,
  sort_order         integer   NOT NULL DEFAULT 0,
  created_at         timestamptz NOT NULL DEFAULT now(),
  updated_at         timestamptz NOT NULL DEFAULT now(),
  created_by         uuid      DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer   NOT NULL DEFAULT 1,
  change_seq         bigint    NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, product_id, modifier_group_id),
  FOREIGN KEY (tenant_id, product_id)        REFERENCES catalog.products (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, modifier_group_id) REFERENCES catalog.modifier_groups (tenant_id, id)
);
SELECT app.register_table('catalog.product_modifier_groups');

-- -------------------------------------------------------------- assortments --
-- Per-org-node overrides of inherited catalog data. Resolution: nearest
-- ancestor-or-self row wins, field by field (NULL = inherit).
-- e.g. HQ ranges a SKU everywhere; Region VisMin de-ranges it; Store 014 renames it.
CREATE TABLE catalog.assortments (
  tenant_id        uuid         NOT NULL,
  id               uuid         NOT NULL DEFAULT uuidv7(),
  org_unit_id      uuid         NOT NULL,
  variant_id       uuid         NOT NULL,
  is_ranged        boolean,                                  -- carried at this node?
  is_sellable      boolean,
  is_purchasable   boolean,
  display_name     text,
  i18n             jsonb,
  sort_order       integer,
  attributes       jsonb,
  created_at       timestamptz  NOT NULL DEFAULT now(),
  updated_at       timestamptz  NOT NULL DEFAULT now(),
  created_by       uuid         DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer      NOT NULL DEFAULT 1,
  change_seq       bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, org_unit_id, variant_id),
  FOREIGN KEY (tenant_id, org_unit_id) REFERENCES org.org_units (tenant_id, id),
  FOREIGN KEY (tenant_id, variant_id)  REFERENCES catalog.product_variants (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX ix_assortments_variant ON catalog.assortments (tenant_id, variant_id);
CREATE TRIGGER trg_policy BEFORE INSERT OR UPDATE ON catalog.assortments
  FOR EACH ROW EXECUTE FUNCTION org.tg_enforce_policy('catalog.assortment', 'override', 'org_unit_id');
SELECT app.register_table('catalog.assortments');

-- +goose StatementBegin
-- Effective catalog view of one variant at one org node (typically a location's
-- org unit). Visibility rule: the product's owner must be an ancestor-or-self
-- of the node (HQ items flow down; a franchisee's local items stay local).
CREATE FUNCTION catalog.effective_variant(p_org_unit_id uuid, p_variant_id uuid)
RETURNS TABLE (variant_id uuid, sku citext, display_name text, is_visible boolean,
               is_ranged boolean, is_sellable boolean, is_purchasable boolean)
LANGUAGE sql STABLE AS $$
  WITH node AS (
    SELECT path FROM org.org_units
     WHERE tenant_id = app.current_tenant_id() AND id = p_org_unit_id),
  v AS (
    SELECT pv.id, pv.sku, COALESCE(pv.name, p.name) AS name,
           p.is_sellable, p.is_purchasable, owner.path AS owner_path,
           (pv.status = 'active' AND p.status = 'active') AS active
      FROM catalog.product_variants pv
      JOIN catalog.products p ON p.tenant_id = pv.tenant_id AND p.id = pv.product_id
      JOIN org.org_units owner ON owner.tenant_id = p.tenant_id AND owner.id = p.owner_org_unit_id
     WHERE pv.tenant_id = app.current_tenant_id() AND pv.id = p_variant_id),
  ovr AS (
    SELECT a.*, ou.depth
      FROM catalog.assortments a
      JOIN org.org_units ou ON ou.tenant_id = a.tenant_id AND ou.id = a.org_unit_id
      JOIN node ON ou.path @> node.path
     WHERE a.tenant_id = app.current_tenant_id() AND a.variant_id = p_variant_id)
  SELECT v.id, v.sku,
         COALESCE((SELECT o.display_name FROM ovr o WHERE o.display_name IS NOT NULL ORDER BY o.depth DESC LIMIT 1), v.name),
         (v.owner_path @> (SELECT path FROM node)) AND v.active,
         COALESCE((SELECT o.is_ranged FROM ovr o WHERE o.is_ranged IS NOT NULL ORDER BY o.depth DESC LIMIT 1), true),
         v.is_sellable AND COALESCE((SELECT o.is_sellable FROM ovr o WHERE o.is_sellable IS NOT NULL ORDER BY o.depth DESC LIMIT 1), true),
         v.is_purchasable AND COALESCE((SELECT o.is_purchasable FROM ovr o WHERE o.is_purchasable IS NOT NULL ORDER BY o.depth DESC LIMIT 1), true)
    FROM v
$$;

-- Convert a quantity between two UoMs of a product (packaging first, then class).
CREATE FUNCTION catalog.convert_qty(p_product_id uuid, p_qty numeric, p_from_uom uuid, p_to_uom uuid)
RETURNS numeric LANGUAGE sql STABLE AS $$
  WITH f AS (
    SELECT
      (SELECT factor_to_base FROM catalog.product_uoms
        WHERE tenant_id = app.current_tenant_id() AND product_id = p_product_id AND uom_id = p_from_uom) AS pf,
      (SELECT factor_to_base FROM catalog.product_uoms
        WHERE tenant_id = app.current_tenant_id() AND product_id = p_product_id AND uom_id = p_to_uom) AS pt,
      (SELECT class_factor FROM catalog.uoms WHERE tenant_id = app.current_tenant_id() AND id = p_from_uom) AS cf,
      (SELECT class_factor FROM catalog.uoms WHERE tenant_id = app.current_tenant_id() AND id = p_to_uom) AS ct,
      (SELECT uom_class FROM catalog.uoms WHERE tenant_id = app.current_tenant_id() AND id = p_from_uom) AS cc_from,
      (SELECT uom_class FROM catalog.uoms WHERE tenant_id = app.current_tenant_id() AND id = p_to_uom) AS cc_to,
      (SELECT base_uom_id FROM catalog.products WHERE tenant_id = app.current_tenant_id() AND id = p_product_id) AS base)
  SELECT CASE
    WHEN p_from_uom = p_to_uom THEN p_qty
    WHEN (pf IS NOT NULL OR p_from_uom = base) AND (pt IS NOT NULL OR p_to_uom = base)
      THEN p_qty * COALESCE(pf, 1) / COALESCE(pt, 1)
    WHEN cf IS NOT NULL AND ct IS NOT NULL AND cc_from = cc_to
      THEN p_qty * cf / ct
    ELSE NULL END                                            -- not convertible
  FROM f
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS catalog.convert_qty(uuid, numeric, uuid, uuid);
DROP FUNCTION IF EXISTS catalog.effective_variant(uuid, uuid);
DROP TABLE IF EXISTS catalog.assortments, catalog.product_modifier_groups, catalog.modifier_options,
  catalog.modifier_groups, catalog.recipe_components, catalog.recipes, catalog.bundle_components,
  catalog.scale_barcode_formats, catalog.barcodes, catalog.product_uoms, catalog.variant_option_values,
  catalog.product_variants, catalog.products, catalog.attribute_options, catalog.attributes,
  catalog.brands, catalog.categories, catalog.uoms CASCADE;
