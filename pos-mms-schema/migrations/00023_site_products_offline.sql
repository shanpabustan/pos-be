-- +goose Up
-- =============================================================================
-- Phase 8b: site products (per-site assortment) and offline POS sign-in.
--
-- Site products: catalog.assortments (00006) already holds per-node overrides
-- and sales.post_sale already refuses items that are not visible + ranged +
-- sellable at the location. This adds:
--   * tenant setting catalog.ranged_by_default (default true). false = a
--     "closed" assortment: a product is carried only where it is explicitly
--     ranged on the site or an ancestor node (region, brand, root).
--   * catalog.site_products(location)            every variant with its effective state
--   * catalog.availability_changes(location, ..) change feed for POS devices
--
-- Offline sign-in:
--   * iam.offline_roster(location)  staff allowed at a site with a PIN, their
--     PIN hash (argon2id) and the permissions they hold at that site.
-- =============================================================================

-- +goose StatementBegin
-- Same rules as 00006, plus the ranged-by-default setting.
CREATE OR REPLACE FUNCTION catalog.effective_variant(p_org_unit_id uuid, p_variant_id uuid)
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
         COALESCE((SELECT o.is_ranged FROM ovr o WHERE o.is_ranged IS NOT NULL ORDER BY o.depth DESC LIMIT 1),
                  platform.setting_bool('catalog.ranged_by_default', true)),
         v.is_sellable AND COALESCE((SELECT o.is_sellable FROM ovr o WHERE o.is_sellable IS NOT NULL ORDER BY o.depth DESC LIMIT 1), true),
         v.is_purchasable AND COALESCE((SELECT o.is_purchasable FROM ovr o WHERE o.is_purchasable IS NOT NULL ORDER BY o.depth DESC LIMIT 1), true)
    FROM v
$$;

-- Every variant of the tenant as seen from one site. is_available = what the
-- POS may sell there (the same test sales.post_sale applies).
CREATE FUNCTION catalog.site_products(p_location_id uuid)
RETURNS TABLE (variant_id uuid, product_id uuid, sku text, display_name text, category_id uuid,
               is_visible boolean, is_ranged boolean, is_sellable boolean, is_purchasable boolean,
               is_available boolean, site_override_id uuid, site_is_ranged boolean, site_is_sellable boolean)
LANGUAGE sql STABLE AS $$
  SELECT pv.id, pv.product_id, pv.sku::text, ev.display_name, p.category_id,
         ev.is_visible, ev.is_ranged, ev.is_sellable, ev.is_purchasable,
         (ev.is_visible AND ev.is_ranged AND ev.is_sellable),
         a.id, a.is_ranged, a.is_sellable
    FROM org.locations l
    JOIN catalog.product_variants pv ON pv.tenant_id = l.tenant_id
    JOIN catalog.products p ON p.tenant_id = pv.tenant_id AND p.id = pv.product_id
    CROSS JOIN LATERAL catalog.effective_variant(l.org_unit_id, pv.id) ev
    LEFT JOIN catalog.assortments a ON a.tenant_id = l.tenant_id AND a.org_unit_id = l.org_unit_id AND a.variant_id = pv.id
   WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id
     AND pv.status <> 'archived' AND p.status <> 'archived'
$$;

-- POS feed: variants whose availability at the site may have changed after
-- p_since (variant, product or any assortment row on the site's path). The
-- cursor is change_seq; a change of catalog.ranged_by_default needs a full
-- re-pull (since = 0).
CREATE FUNCTION catalog.availability_changes(p_location_id uuid, p_since bigint, p_limit integer)
RETURNS TABLE (change_seq bigint, variant_id uuid, sku text, display_name text,
               is_visible boolean, is_ranged boolean, is_sellable boolean, is_available boolean)
LANGUAGE sql STABLE AS $$
  WITH node AS (
    SELECT ou.id, ou.path FROM org.locations l
      JOIN org.org_units ou ON ou.tenant_id = l.tenant_id AND ou.id = l.org_unit_id
     WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id),
  changed AS (
    SELECT pv.id AS variant_id, pv.change_seq FROM catalog.product_variants pv
     WHERE pv.tenant_id = app.current_tenant_id() AND pv.change_seq > p_since
    UNION ALL
    SELECT pv.id, p.change_seq FROM catalog.products p
      JOIN catalog.product_variants pv ON pv.tenant_id = p.tenant_id AND pv.product_id = p.id
     WHERE p.tenant_id = app.current_tenant_id() AND p.change_seq > p_since
    UNION ALL
    SELECT a.variant_id, a.change_seq FROM catalog.assortments a
      JOIN org.org_units ou ON ou.tenant_id = a.tenant_id AND ou.id = a.org_unit_id
      JOIN node ON ou.path @> node.path
     WHERE a.tenant_id = app.current_tenant_id() AND a.change_seq > p_since),
  c AS (
    SELECT variant_id, max(change_seq) AS seq FROM changed GROUP BY variant_id
     ORDER BY 2 LIMIT p_limit)
  SELECT c.seq, ev.variant_id, ev.sku::text, ev.display_name, ev.is_visible, ev.is_ranged, ev.is_sellable,
         (ev.is_visible AND ev.is_ranged AND ev.is_sellable)
    FROM c, node, LATERAL catalog.effective_variant(node.id, c.variant_id) ev
   ORDER BY c.seq
$$;

-- Staff who may sign in offline at a site: active, not platform support,
-- allowed at the site, with a PIN. permissions = codes held at the site's
-- node (a role on an ancestor counts). Runs with app.tenant_id set.
CREATE FUNCTION iam.offline_roster(p_location_id uuid)
RETURNS TABLE (membership_id uuid, user_id uuid, display_name text, employee_code text,
               pin_hash text, pin_rotated_at timestamptz, locked_until timestamptz, permissions text[])
LANGUAGE sql STABLE AS $$
  WITH site AS (
    SELECT l.id, ou.path FROM org.locations l
      JOIN org.org_units ou ON ou.tenant_id = l.tenant_id AND ou.id = l.org_unit_id
     WHERE l.tenant_id = app.current_tenant_id() AND l.id = p_location_id)
  SELECT m.id, u.id, u.display_name, m.employee_code::text, pc.pin_hash, pc.rotated_at, pc.locked_until,
         ARRAY(SELECT DISTINCT rp.permission_code
                 FROM iam.membership_roles mr
                 JOIN iam.role_permissions rp ON rp.tenant_id = mr.tenant_id AND rp.role_id = mr.role_id
                 JOIN org.org_units scope ON scope.tenant_id = mr.tenant_id AND scope.id = mr.org_unit_id
                WHERE mr.tenant_id = m.tenant_id AND mr.membership_id = m.id
                  AND scope.path @> site.path
                  AND mr.valid_from <= now() AND (mr.valid_to IS NULL OR mr.valid_to > now())
                ORDER BY 1)
    FROM site
    JOIN iam.tenant_memberships m ON m.tenant_id = app.current_tenant_id()
    JOIN iam.users u ON u.id = m.user_id
    JOIN iam.pos_credentials pc ON pc.tenant_id = m.tenant_id AND pc.membership_id = m.id
   WHERE m.status = 'active' AND u.status = 'active' AND NOT m.is_platform_support
     AND m.employee_code IS NOT NULL
     AND (SELECT a IS NULL OR site.id = ANY (a) FROM iam.accessible_location_ids(m.id) a)
   ORDER BY u.display_name
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS iam.offline_roster(uuid);
DROP FUNCTION IF EXISTS catalog.availability_changes(uuid, bigint, integer);
DROP FUNCTION IF EXISTS catalog.site_products(uuid);
-- +goose StatementBegin
-- restore the 00006 definition (no ranged-by-default setting)
CREATE OR REPLACE FUNCTION catalog.effective_variant(p_org_unit_id uuid, p_variant_id uuid)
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
-- +goose StatementEnd
