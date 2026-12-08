package script

// ------------------------------------------------------------ site products --

// RLS + location scope: a site outside the caller's scope is "not found".
const LocationOrgUnit = `SELECT org_unit_id AS id FROM org.locations WHERE tenant_id = app.current_tenant_id() AND id = ?`

const OrgUnitExists = `SELECT id FROM org.org_units WHERE tenant_id = app.current_tenant_id() AND id = ?`

const SiteProducts = `
SELECT sp.* FROM catalog.site_products(?) sp
 WHERE (?::text IS NULL OR sp.sku ILIKE '%' || ? || '%' OR sp.display_name ILIKE '%' || ? || '%')
   AND (?::uuid IS NULL OR sp.category_id = ?)
   AND (NOT ? OR sp.is_available)
   AND (NOT ? OR sp.site_override_id IS NOT NULL)
 ORDER BY sp.display_name, sp.sku
 LIMIT ? OFFSET ?`

// Full override state of one variant at one node (NULL = inherit). The policy
// trigger (org.tg_enforce_policy) can refuse overrides below a locked node.
const UpsertAssortment = `
INSERT INTO catalog.assortments (tenant_id, org_unit_id, variant_id, is_ranged, is_sellable, is_purchasable,
                                 display_name, sort_order)
SELECT app.current_tenant_id(), ?, v.id, ?, ?, ?, ?, ?
  FROM catalog.product_variants v WHERE v.tenant_id = app.current_tenant_id() AND v.id = ?
ON CONFLICT (tenant_id, org_unit_id, variant_id) DO UPDATE
   SET is_ranged = EXCLUDED.is_ranged, is_sellable = EXCLUDED.is_sellable,
       is_purchasable = EXCLUDED.is_purchasable, display_name = EXCLUDED.display_name,
       sort_order = EXCLUDED.sort_order
RETURNING id`

// Reset keeps the row (all NULL = inherit) so the change reaches POS feeds.
const ResetAssortment = `
UPDATE catalog.assortments
   SET is_ranged = NULL, is_sellable = NULL, is_purchasable = NULL, display_name = NULL, sort_order = NULL
 WHERE tenant_id = app.current_tenant_id() AND id = ?
RETURNING org_unit_id AS id`

const AssortmentOrgUnit = `SELECT org_unit_id AS id FROM catalog.assortments WHERE tenant_id = app.current_tenant_id() AND id = ?`

const assortmentCols = `
SELECT a.id, a.org_unit_id, ou.code::text AS org_unit_code, ou.unit_type AS org_unit_type, a.variant_id,
       v.sku::text AS sku, a.is_ranged, a.is_sellable, a.is_purchasable, a.display_name, a.sort_order,
       a.updated_at, a.version, l.id AS location_id
  FROM catalog.assortments a
  JOIN org.org_units ou ON ou.tenant_id = a.tenant_id AND ou.id = a.org_unit_id
  JOIN catalog.product_variants v ON v.tenant_id = a.tenant_id AND v.id = a.variant_id
  LEFT JOIN org.locations l ON l.tenant_id = a.tenant_id AND l.org_unit_id = a.org_unit_id`

const ListAssortments = assortmentCols + `
 WHERE a.tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR a.org_unit_id = ?)
   AND (?::uuid IS NULL OR a.variant_id = ?)
   AND (a.is_ranged IS NOT NULL OR a.is_sellable IS NOT NULL OR a.is_purchasable IS NOT NULL
        OR a.display_name IS NOT NULL OR a.sort_order IS NOT NULL)
 ORDER BY ou.path, v.sku
 LIMIT ? OFFSET ?`

const AvailabilityChanges = `SELECT * FROM catalog.availability_changes(?, ?, ?)`

const RangedByDefault = `SELECT platform.setting_bool('catalog.ranged_by_default', true)`

// ------------------------------------------------------------ tax categories --

const ListTaxCategories = `
SELECT c.id, c.code::text AS code, c.name, c.description,
       COALESCE((SELECT jsonb_agg(jsonb_build_object('jurisdiction', j.code::text, 'tax_code', r.tax_code,
                   'name', r.name, 'rate', r.rate, 'report_bucket', r.report_bucket,
                   'valid_from', r.valid_from, 'valid_to', r.valid_to) ORDER BY j.code, r.valid_from)
                   FROM tax.tax_rates r
                   JOIN tax.jurisdictions j ON j.tenant_id = r.tenant_id AND j.id = r.jurisdiction_id
                  WHERE r.tenant_id = c.tenant_id AND r.tax_category_id = c.id
                    AND (r.valid_to IS NULL OR r.valid_to > current_date)), '[]') AS rates
  FROM tax.tax_categories c
 WHERE c.tenant_id = app.current_tenant_id()
 ORDER BY c.code`
