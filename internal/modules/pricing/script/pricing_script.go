// Package script: pricing SQL (tenant transaction / RLS).
package script

const priceListCols = `id, owner_org_unit_id, code::text AS code, name, list_type, currency_code,
       prices_include_tax, valid_from, valid_to, status, version`

const assignmentCols = `id, price_list_id, org_unit_id, channel, customer_group_id, priority,
       valid_from, valid_to, version`

const itemCols = `id, price_list_id, variant_id, uom_id, min_qty, price, valid_from, valid_to, version`

const ListPriceLists = `
SELECT ` + priceListCols + `
  FROM pricing.price_lists
 WHERE tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR status = ?)
 ORDER BY code`

const GetPriceList = `
SELECT ` + priceListCols + `
  FROM pricing.price_lists
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

// org.tg_enforce_policy('pricing.price','create') runs on insert.
const InsertPriceList = `
INSERT INTO pricing.price_lists (tenant_id, owner_org_unit_id, code, name, list_type, currency_code,
                                 prices_include_tax, valid_from, valid_to, status)
VALUES (app.current_tenant_id(), ?, ?, ?, COALESCE(NULLIF(?, ''), 'retail'), ?,
        COALESCE(?, true), ?, ?, COALESCE(NULLIF(?, ''), 'active'))
RETURNING ` + priceListCols

const ListAssignments = `
SELECT ` + assignmentCols + `
  FROM pricing.price_list_assignments
 WHERE tenant_id = app.current_tenant_id() AND price_list_id = ?
 ORDER BY priority DESC`

// org.tg_enforce_policy('pricing.price','override','org_unit_id') rejects
// assignments below a node that locked prices (=> 403 POLICY_VIOLATION).
const InsertAssignment = `
INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel,
                                            customer_group_id, priority, valid_from, valid_to)
VALUES (app.current_tenant_id(), ?, ?, COALESCE(NULLIF(?, ''), 'any'), ?, ?, ?, ?)
RETURNING ` + assignmentCols

const ListItems = `
SELECT ` + itemCols + `
  FROM pricing.price_list_items
 WHERE tenant_id = app.current_tenant_id() AND price_list_id = ?
   AND (?::uuid IS NULL OR variant_id = ?)
   AND (?::boolean IS NOT TRUE OR (valid_from <= now() AND (valid_to IS NULL OR valid_to > now())))
 ORDER BY variant_id, uom_id, min_qty, valid_from DESC
 LIMIT ? OFFSET ?`

// Serialises concurrent price changes on the same list.
const LockPriceList = `
SELECT id FROM pricing.price_lists
 WHERE tenant_id = app.current_tenant_id() AND id = ?
 FOR UPDATE`

// Close the row that is open at :valid_from for the same key.
const ClosePriceItem = `
UPDATE pricing.price_list_items
   SET valid_to = ?
 WHERE tenant_id = app.current_tenant_id()
   AND price_list_id = ? AND variant_id = ? AND uom_id = ? AND min_qty = ?
   AND valid_from < ? AND (valid_to IS NULL OR valid_to > ?)`

const InsertPriceItem = `
INSERT INTO pricing.price_list_items (tenant_id, price_list_id, variant_id, uom_id, min_qty, price, valid_from)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?)
RETURNING ` + itemCols

// pricing.resolve_price: inheritance down the org tree, policy locks, channel,
// customer group, currency, validity and quantity tiers.
const ResolvePrice = `
SELECT price_list_id, price_list_item_id, unit_price, currency_code, prices_include_tax, assigned_org_unit_id
  FROM pricing.resolve_price(?::uuid, ?::uuid, ?::uuid, ?::numeric, ?::text, ?::uuid, ?::char(3), ?::timestamptz)`

const ListDiscountTypes = `
SELECT id, owner_org_unit_id, code::text AS code, name, scope, calc_method, default_value, max_value, base,
       tax_effect, is_statutory, is_stackable, excludes_promotions, requires_approval, required_permission,
       capture_fields, status
  FROM pricing.discount_types
 WHERE tenant_id = app.current_tenant_id() AND status = 'active'
 ORDER BY is_statutory DESC, code`

const ListPromotions = `
SELECT id, owner_org_unit_id, code::text AS code, name, receipt_label, promo_type, conditions, rewards,
       priority, is_stackable, requires_coupon, starts_at, ends_at, status
  FROM pricing.promotions
 WHERE tenant_id = app.current_tenant_id()
   AND (NOT ?::boolean OR (status = 'active' AND starts_at <= now() AND (ends_at IS NULL OR ends_at > now())))
 ORDER BY priority DESC, code`
