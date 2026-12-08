// Package script: catalog SQL (tenant transaction / RLS).
package script

const productCols = `id, owner_org_unit_id, code::text AS code, name, short_name, description,
       category_id, brand_id, product_type, inventory_mode, tracking_mode, base_uom_id,
       tax_category_id, is_weighed, is_sellable, is_purchasable, is_returnable,
       allow_price_override, age_restricted_min, shelf_life_days, has_variants, attributes,
       tags, status, version, change_seq, created_at, updated_at`

const variantCols = `id, product_id, sku::text AS sku, name, variant_label, is_default, weight_g,
       attributes, sort_order, status, version, change_seq`

const barcodeCols = `id, variant_id, uom_id, barcode, barcode_type, is_primary, change_seq`

// visible_at: products whose owner is an ancestor-or-self of the node
// (HQ items flow down; a franchisee's own items stay local).
const ListProducts = `
SELECT ` + productCols + `
  FROM catalog.products p
 WHERE p.tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR p.status = ?)
   AND (?::uuid IS NULL OR p.category_id = ?)
   AND (?::uuid IS NULL OR p.brand_id = ?)
   AND (?::text IS NULL OR p.code ILIKE '%' || ? || '%' OR p.name ILIKE '%' || ? || '%'
        OR EXISTS (SELECT 1 FROM catalog.product_variants v
                    WHERE v.tenant_id = p.tenant_id AND v.product_id = p.id AND v.sku = ?::citext))
   AND (?::uuid IS NULL OR EXISTS (
          SELECT 1 FROM org.org_units owner, org.org_units node
           WHERE owner.tenant_id = p.tenant_id AND owner.id = p.owner_org_unit_id
             AND node.tenant_id = p.tenant_id AND node.id = ?
             AND owner.path @> node.path))
 ORDER BY p.code
 LIMIT ? OFFSET ?`

const GetProduct = `
SELECT ` + productCols + `
  FROM catalog.products
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const ProductExists = `SELECT EXISTS (SELECT 1 FROM catalog.products WHERE tenant_id = app.current_tenant_id() AND id = ?)`

// org.tg_enforce_policy('catalog.product','create') runs on insert.
const InsertProduct = `
INSERT INTO catalog.products (
  tenant_id, owner_org_unit_id, code, name, short_name, description, category_id, brand_id,
  product_type, inventory_mode, tracking_mode, base_uom_id, tax_category_id,
  is_weighed, is_sellable, is_purchasable, is_returnable, allow_price_override,
  age_restricted_min, shelf_life_days, has_variants, attributes, tags, status)
VALUES (
  app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?,
  ?, ?, ?, ?, ?,
  ?, COALESCE(?, true), COALESCE(?, true), COALESCE(?, true), ?,
  ?, ?, ?, COALESCE(?::jsonb, '{}'::jsonb), COALESCE(?::text[], '{}'), COALESCE(NULLIF(?, ''), 'active'))
RETURNING ` + productCols

const UpdateProduct = `
UPDATE catalog.products
   SET name                 = COALESCE(?, name),
       short_name           = COALESCE(?, short_name),
       description          = COALESCE(?, description),
       category_id          = COALESCE(?, category_id),
       brand_id             = COALESCE(?, brand_id),
       is_sellable          = COALESCE(?, is_sellable),
       is_purchasable       = COALESCE(?, is_purchasable),
       is_returnable        = COALESCE(?, is_returnable),
       allow_price_override = COALESCE(?, allow_price_override),
       age_restricted_min   = COALESCE(?, age_restricted_min),
       shelf_life_days      = COALESCE(?, shelf_life_days),
       attributes           = COALESCE(?::jsonb, attributes),
       tags                 = COALESCE(?::text[], tags),
       status               = COALESCE(?, status)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + productCols

const MarkHasVariants = `
UPDATE catalog.products SET has_variants = true
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND NOT has_variants`

// ----------------------------------------------------------------- variants --

const ListVariantsByProduct = `
SELECT ` + variantCols + `
  FROM catalog.product_variants
 WHERE tenant_id = app.current_tenant_id() AND product_id = ?
 ORDER BY sort_order, sku`

const InsertVariant = `
INSERT INTO catalog.product_variants (tenant_id, product_id, sku, name, variant_label, is_default,
                                      weight_g, attributes, sort_order)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, COALESCE(?::jsonb, '{}'::jsonb), ?)
RETURNING ` + variantCols

const ListBarcodesByProduct = `
SELECT b.id, b.variant_id, b.uom_id, b.barcode, b.barcode_type, b.is_primary, b.change_seq
  FROM catalog.barcodes b
  JOIN catalog.product_variants v ON v.tenant_id = b.tenant_id AND v.id = b.variant_id
 WHERE b.tenant_id = app.current_tenant_id() AND v.product_id = ?
 ORDER BY b.is_primary DESC, b.barcode`

const InsertBarcode = `
INSERT INTO catalog.barcodes (tenant_id, variant_id, uom_id, barcode, barcode_type, is_primary)
VALUES (app.current_tenant_id(), ?, ?, ?, COALESCE(NULLIF(?, ''), 'EAN13'), ?)
RETURNING ` + barcodeCols

// --------------------------------------------------------------- reference --

const ListUoms = `
SELECT id, code::text AS code, name, uom_class, decimals, class_factor
  FROM catalog.uoms
 WHERE tenant_id = app.current_tenant_id()
 ORDER BY uom_class, code`

const ListCategories = `
SELECT id, owner_org_unit_id, parent_id, code::text AS code, name, depth, sort_order, status
  FROM catalog.categories
 WHERE tenant_id = app.current_tenant_id()
 ORDER BY path, sort_order`

// --------------------------------------------------------------- POS scan --

// Barcode -> item snapshot + effective availability at the location's org
// node (catalog.effective_variant applies ownership and assortment overrides).
const ScanBarcode = `
SELECT b.barcode, COALESCE(b.uom_id, p.base_uom_id) AS uom_id,
       v.id AS variant_id, v.sku::text AS sku, ev.display_name, v.variant_label,
       p.id AS product_id, p.product_type, p.inventory_mode, p.tracking_mode,
       p.base_uom_id, p.tax_category_id, p.is_weighed, p.allow_price_override,
       p.age_restricted_min, ev.is_visible, ev.is_ranged, ev.is_sellable,
       l.id AS location_id, l.org_unit_id AS location_org_unit_id
  FROM catalog.barcodes b
  JOIN catalog.product_variants v ON v.tenant_id = b.tenant_id AND v.id = b.variant_id
  JOIN catalog.products p         ON p.tenant_id = v.tenant_id AND p.id = v.product_id
  JOIN org.locations l            ON l.tenant_id = b.tenant_id AND l.id = ?
  CROSS JOIN LATERAL catalog.effective_variant(l.org_unit_id, v.id) ev
 WHERE b.tenant_id = app.current_tenant_id() AND b.barcode = ?`

// ---------------------------------------------------------- sync (change_seq) --

const ProductChanges = `
SELECT ` + productCols + `
  FROM catalog.products
 WHERE tenant_id = app.current_tenant_id() AND change_seq > ?
 ORDER BY change_seq
 LIMIT ?`

const VariantChanges = `
SELECT ` + variantCols + `
  FROM catalog.product_variants
 WHERE tenant_id = app.current_tenant_id() AND change_seq > ?
 ORDER BY change_seq
 LIMIT ?`

const BarcodeChanges = `
SELECT ` + barcodeCols + `
  FROM catalog.barcodes
 WHERE tenant_id = app.current_tenant_id() AND change_seq > ?
 ORDER BY change_seq
 LIMIT ?`
