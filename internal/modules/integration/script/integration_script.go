// Package script: integration SQL (webhooks, external refs, idempotency keys,
// CSV import row statements).
package script

const webhookCols = `id, name, url, event_types, org_unit_scope, status, failure_count, last_success_at, created_at, version`

const ListWebhooks = `SELECT ` + webhookCols + ` FROM integration.webhook_subscriptions
 WHERE tenant_id = app.current_tenant_id() ORDER BY name`

const GetWebhook = `SELECT ` + webhookCols + ` FROM integration.webhook_subscriptions
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const InsertWebhook = `
INSERT INTO integration.webhook_subscriptions (tenant_id, name, url, event_types, secret_ciphertext, org_unit_scope)
VALUES (app.current_tenant_id(), ?, ?, ?::text[], ?, ?) RETURNING ` + webhookCols

const UpdateWebhook = `
UPDATE integration.webhook_subscriptions
   SET name = COALESCE(?, name), url = COALESCE(?, url), event_types = COALESCE(?::text[], event_types),
       status = COALESCE(?, status), failure_count = CASE WHEN ? = 'active' THEN 0 ELSE failure_count END
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + webhookCols

const WebhookExists = `SELECT EXISTS (SELECT 1 FROM integration.webhook_subscriptions WHERE tenant_id = app.current_tenant_id() AND id = ?)`

const RotateSecret = `
UPDATE integration.webhook_subscriptions SET secret_ciphertext = ?
 WHERE tenant_id = app.current_tenant_id() AND id = ? RETURNING ` + webhookCols

const DeleteWebhook = `DELETE FROM integration.webhook_subscriptions WHERE tenant_id = app.current_tenant_id() AND id = ?`

const ListDeliveries = `
SELECT id, created_at, event_id, event_type, status, attempts, next_retry_at, response_code, last_error, delivered_at
  FROM integration.webhook_deliveries
 WHERE tenant_id = app.current_tenant_id() AND subscription_id = ?
   AND created_at > now() - interval '30 days' AND (?::text IS NULL OR status = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

// ---------------------------------------------------------- external refs --

const refCols = `id, system::text AS system, entity_type, entity_id, external_id, metadata, updated_at`

const FindRefs = `SELECT ` + refCols + ` FROM integration.external_refs
 WHERE tenant_id = app.current_tenant_id() AND system = ?::citext AND entity_type = ?
   AND (?::text IS NULL OR external_id = ?) AND (?::uuid IS NULL OR entity_id = ?)
 ORDER BY updated_at DESC LIMIT ? OFFSET ?`

const UpsertRef = `
INSERT INTO integration.external_refs AS r (tenant_id, system, entity_type, entity_id, external_id, metadata)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, COALESCE(?::jsonb, '{}'::jsonb))
ON CONFLICT (tenant_id, system, entity_type, entity_id)
DO UPDATE SET external_id = EXCLUDED.external_id, metadata = EXCLUDED.metadata
RETURNING ` + refCols

const DeleteRef = `DELETE FROM integration.external_refs WHERE tenant_id = app.current_tenant_id() AND id = ?`

// ------------------------------------------------------- idempotency keys --

const ClaimKey = `
INSERT INTO integration.idempotency_keys (tenant_id, key, request_hash, method, path)
VALUES (app.current_tenant_id(), ?, ?, ?, ?)
ON CONFLICT DO NOTHING RETURNING key`

const GetKey = `
SELECT request_hash, response_status, response_body::text AS response_body, (locked_until > now()) AS locked,
       (expires_at < now()) AS expired
  FROM integration.idempotency_keys WHERE tenant_id = app.current_tenant_id() AND key = ? FOR UPDATE`

const RetakeKey = `
UPDATE integration.idempotency_keys
   SET request_hash = ?, response_status = NULL, response_body = NULL,
       locked_until = now() + interval '60 seconds', expires_at = now() + interval '24 hours'
 WHERE tenant_id = app.current_tenant_id() AND key = ?`

const CompleteKey = `
UPDATE integration.idempotency_keys SET response_status = ?, response_body = ?::jsonb
 WHERE tenant_id = app.current_tenant_id() AND key = ?`

const ReleaseKey = `DELETE FROM integration.idempotency_keys WHERE tenant_id = app.current_tenant_id() AND key = ?`

// ---------------------------------------------------------------- imports --

const jobCols = `id, job_type, status, file_name, total_rows, succeeded_rows, failed_rows, started_at, finished_at, created_at`

const InsertJob = `
INSERT INTO integration.import_jobs (tenant_id, job_type, status, file_name, started_at)
VALUES (app.current_tenant_id(), ?, 'running', ?, now()) RETURNING id`

const FinishJob = `
UPDATE integration.import_jobs
   SET status = ?, total_rows = ?, succeeded_rows = ?, failed_rows = ?, finished_at = now()
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const GetJob = `SELECT ` + jobCols + ` FROM integration.import_jobs WHERE tenant_id = app.current_tenant_id() AND id = ?`

const ListJobs = `SELECT ` + jobCols + ` FROM integration.import_jobs WHERE tenant_id = app.current_tenant_id()
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const JobErrors = `SELECT row_no, error, row_data FROM integration.import_job_errors
 WHERE tenant_id = app.current_tenant_id() AND job_id = ? ORDER BY row_no LIMIT 1000`

const InsertJobError = `
INSERT INTO integration.import_job_errors (tenant_id, job_id, row_no, error, row_data)
VALUES (app.current_tenant_id(), ?, ?, ?, ?::jsonb)`

// row statements -----------------------------------------------------------

// products: code, name, sku, barcode, base_uom_code, tax_category_code, category_code, owner_org_unit_code
const ImportProductInsert = `
INSERT INTO catalog.products (tenant_id, owner_org_unit_id, code, name, category_id, base_uom_id, tax_category_id)
SELECT app.current_tenant_id(),
       COALESCE((SELECT id FROM org.org_units WHERE tenant_id = app.current_tenant_id() AND code = NULLIF(?, '')::citext),
                (SELECT id FROM org.org_units WHERE tenant_id = app.current_tenant_id() AND parent_id IS NULL)),
       ?, ?,
       (SELECT id FROM catalog.categories WHERE tenant_id = app.current_tenant_id() AND code = NULLIF(?, '')::citext),
       u.id, tc.id
  FROM catalog.uoms u, tax.tax_categories tc
 WHERE u.tenant_id = app.current_tenant_id() AND u.code = ?::citext
   AND tc.tenant_id = app.current_tenant_id() AND tc.code = ?::citext
RETURNING id`

const ImportProductCheck = `SELECT EXISTS (SELECT 1 FROM catalog.products WHERE tenant_id = app.current_tenant_id() AND code = ?::citext)`

const ImportVariantInsert = `
INSERT INTO catalog.product_variants (tenant_id, product_id, sku, is_default)
VALUES (app.current_tenant_id(), ?, ?, true) RETURNING id`

const ImportBarcodeInsert = `
INSERT INTO catalog.barcodes (tenant_id, variant_id, barcode, barcode_type, is_primary)
VALUES (app.current_tenant_id(), ?, ?, 'EAN13', true)`

// prices: price_list_code, sku, uom_code, price, min_qty
const ImportPriceClose = `
UPDATE pricing.price_list_items i SET valid_to = now()
  FROM pricing.price_lists pl, catalog.product_variants v, catalog.uoms u
 WHERE i.tenant_id = app.current_tenant_id()
   AND pl.tenant_id = i.tenant_id AND pl.id = i.price_list_id AND pl.code = ?::citext
   AND v.tenant_id = i.tenant_id AND v.id = i.variant_id AND v.sku = ?::citext
   AND u.tenant_id = i.tenant_id AND u.id = i.uom_id AND u.code = ?::citext
   AND i.min_qty = ?::numeric AND i.valid_from < now() AND (i.valid_to IS NULL OR i.valid_to > now())`

const ImportPriceInsert = `
INSERT INTO pricing.price_list_items (tenant_id, price_list_id, variant_id, uom_id, min_qty, price, valid_from)
SELECT app.current_tenant_id(), pl.id, v.id, u.id, ?::numeric, ?::numeric, now()
  FROM pricing.price_lists pl, catalog.product_variants v, catalog.uoms u
 WHERE pl.tenant_id = app.current_tenant_id() AND pl.code = ?::citext
   AND v.tenant_id = app.current_tenant_id() AND v.sku = ?::citext
   AND u.tenant_id = app.current_tenant_id() AND u.code = ?::citext
RETURNING id`

// opening_stock: location_code, sku, qty, unit_cost, lot_no, expiry_date
const ImportStockResolve = `
SELECT l.id AS location_id, v.id AS variant_id, p.tracking_mode
  FROM org.locations l, catalog.product_variants v
  JOIN catalog.products p ON p.tenant_id = v.tenant_id AND p.id = v.product_id
 WHERE l.tenant_id = app.current_tenant_id() AND l.code = ?::citext
   AND v.tenant_id = app.current_tenant_id() AND v.sku = ?::citext`

const ImportStockLot = `
INSERT INTO inventory.stock_lots AS sl (tenant_id, variant_id, lot_no, expiry_date, unit_cost)
VALUES (app.current_tenant_id(), ?, ?, NULLIF(?, '')::date, NULLIF(?, '')::numeric)
ON CONFLICT (tenant_id, variant_id, lot_no) DO UPDATE SET expiry_date = COALESCE(sl.expiry_date, EXCLUDED.expiry_date)
RETURNING id`

const ImportStockPost = `
SELECT id FROM inventory.post_movement(p_location_id => ?, p_variant_id => ?, p_qty => ?::numeric,
  p_movement_type => 'opening_balance', p_unit_cost => NULLIF(?, '')::numeric, p_lot_id => ?,
  p_source_doc_type => 'import_job', p_source_doc_id => ?)`

// customers: name, phone, email, customer_no
const ImportCustomer = `
INSERT INTO crm.customers (tenant_id, customer_no, name, phone, email)
VALUES (app.current_tenant_id(), NULLIF(?, ''), ?, NULLIF(?, ''), NULLIF(?, '')::citext) RETURNING id`
