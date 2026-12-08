// Package script: purchasing SQL. Posting runs through purchasing.* DB
// functions (po_transition, post_goods_receipt, post_supplier_return, ...).
package script

const supplierCols = `id, owner_org_unit_id, code::text AS code, name, legal_name, tax_id, currency_code,
       payment_terms_days, lead_time_days, email::text AS email, phone, address, status, version`

const ListSuppliers = `SELECT ` + supplierCols + ` FROM purchasing.suppliers
 WHERE tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR status = ?)
   AND (?::text IS NULL OR code ILIKE '%' || ? || '%' OR name ILIKE '%' || ? || '%')
 ORDER BY name LIMIT ? OFFSET ?`

const GetSupplier = `SELECT ` + supplierCols + ` FROM purchasing.suppliers WHERE tenant_id = app.current_tenant_id() AND id = ?`

const InsertSupplier = `
INSERT INTO purchasing.suppliers (tenant_id, owner_org_unit_id, code, name, legal_name, tax_id, currency_code,
                                  payment_terms_days, lead_time_days, email, phone, address)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, COALESCE(?, 30), COALESCE(?, 7), ?, ?, COALESCE(?::jsonb, '{}'::jsonb))
RETURNING ` + supplierCols

const UpdateSupplier = `
UPDATE purchasing.suppliers
   SET name = COALESCE(?, name), payment_terms_days = COALESCE(?, payment_terms_days),
       lead_time_days = COALESCE(?, lead_time_days), email = COALESCE(?::citext, email), phone = COALESCE(?, phone),
       address = COALESCE(?::jsonb, address), status = COALESCE(?, status)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + supplierCols

const SupplierExists = `SELECT EXISTS (SELECT 1 FROM purchasing.suppliers WHERE tenant_id = app.current_tenant_id() AND id = ?)`

const supplierItemCols = `id, supplier_id, variant_id, supplier_sku, purchase_uom_id, cost, currency_code, lead_time_days,
       moq, pack_multiple, is_preferred, valid_from, valid_to`

const ListSupplierItems = `SELECT ` + supplierItemCols + ` FROM purchasing.supplier_items
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR supplier_id = ?) AND (?::uuid IS NULL OR variant_id = ?)
   AND (valid_to IS NULL OR valid_to > now())
 ORDER BY variant_id, is_preferred DESC, cost LIMIT ? OFFSET ?`

const CloseSupplierItem = `
UPDATE purchasing.supplier_items SET valid_to = ?
 WHERE tenant_id = app.current_tenant_id() AND supplier_id = ? AND variant_id = ? AND purchase_uom_id = ?
   AND valid_from < ? AND (valid_to IS NULL OR valid_to > ?)`

const InsertSupplierItem = `
INSERT INTO purchasing.supplier_items (tenant_id, supplier_id, variant_id, supplier_sku, purchase_uom_id, cost, currency_code,
                                       lead_time_days, moq, pack_multiple, is_preferred, valid_from)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?, COALESCE(?, 1), COALESCE(?, 1), ?, ?)
RETURNING ` + supplierItemCols

// ------------------------------------------------------------ purchase orders --

const poCols = `id, doc_no, legal_entity_id, ship_to_location_id, supplier_id, currency_code, fx_rate, status,
       expected_at, approved_by, approved_at, subtotal, source, notes, created_at, version`

const ListPOs = `SELECT ` + poCols + ` FROM purchasing.purchase_orders
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR supplier_id = ?) AND (?::uuid IS NULL OR ship_to_location_id = ?)
   AND (?::text IS NULL OR status = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const GetPO = `SELECT ` + poCols + ` FROM purchasing.purchase_orders WHERE tenant_id = app.current_tenant_id() AND id = ?`

const POLines = `
SELECT id, line_no, variant_id, uom_id, factor_to_base, qty_ordered, qty_received, qty_cancelled, unit_cost, line_total, supplier_sku
  FROM purchasing.purchase_order_lines WHERE tenant_id = app.current_tenant_id() AND po_id = ? ORDER BY line_no`

const InsertPO = `
INSERT INTO purchasing.purchase_orders (tenant_id, ship_to_location_id, supplier_id, currency_code, fx_rate, expected_at, notes)
VALUES (app.current_tenant_id(), ?, ?, ?, COALESCE(?, 1), ?, ?) RETURNING id`

const InsertPOLine = `
INSERT INTO purchasing.purchase_order_lines (tenant_id, po_id, line_no, variant_id, uom_id, qty_ordered, unit_cost, supplier_sku)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?)`

const POTransition = `SELECT id FROM purchasing.po_transition(?, ?)`

const ApprovalThreshold = `
SELECT (value #>> '{}')::numeric AS threshold FROM platform.tenant_settings
 WHERE tenant_id = app.current_tenant_id() AND key = 'purchasing.approval_threshold'`

// ------------------------------------------------------------- goods receipts --

const receiptCols = `id, doc_no, po_id, location_id, supplier_id, currency_code, fx_rate, supplier_ref, status, received_at, created_at`

const ListReceipts = `SELECT ` + receiptCols + ` FROM purchasing.goods_receipts
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR supplier_id = ?) AND (?::uuid IS NULL OR location_id = ?)
   AND (?::text IS NULL OR status = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const GetReceipt = `SELECT ` + receiptCols + ` FROM purchasing.goods_receipts WHERE tenant_id = app.current_tenant_id() AND id = ?`

const ReceiptLines = `
SELECT id, line_no, po_line_id, variant_id, uom_id, qty, unit_cost, landed_cost, lot_no, expiry_date, serial_nos, lot_id
  FROM purchasing.goods_receipt_lines WHERE tenant_id = app.current_tenant_id() AND receipt_id = ? ORDER BY line_no`

const InsertReceipt = `
INSERT INTO purchasing.goods_receipts (tenant_id, po_id, location_id, supplier_id, currency_code, fx_rate, supplier_ref, notes)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, COALESCE(?, 1), ?, ?) RETURNING id`

const InsertReceiptLine = `
INSERT INTO purchasing.goods_receipt_lines (tenant_id, receipt_id, line_no, po_line_id, variant_id, uom_id, qty, unit_cost,
                                            landed_cost, lot_no, expiry_date, manufactured_on, serial_nos)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?, COALESCE(?, 0), ?, ?::date, ?::date, ?::text[])`

const PostReceipt = `SELECT id FROM purchasing.post_goods_receipt(?)`

// ----------------------------------------------------------- supplier returns --

const supplierReturnCols = `id, doc_no, supplier_id, location_id, receipt_id, reason, status, posted_at`

const GetSupplierReturn = `SELECT ` + supplierReturnCols + ` FROM purchasing.supplier_returns WHERE tenant_id = app.current_tenant_id() AND id = ?`

const SupplierReturnLines = `
SELECT line_no, variant_id, lot_id, serial_id, qty, unit_cost FROM purchasing.supplier_return_lines
 WHERE tenant_id = app.current_tenant_id() AND return_id = ? ORDER BY line_no`

const InsertSupplierReturn = `
INSERT INTO purchasing.supplier_returns (tenant_id, supplier_id, location_id, receipt_id, reason)
VALUES (app.current_tenant_id(), ?, ?, ?, ?) RETURNING id`

const InsertSupplierReturnLine = `
INSERT INTO purchasing.supplier_return_lines (tenant_id, return_id, line_no, variant_id, lot_id, serial_id, qty, unit_cost)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?)`

const PostSupplierReturn = `SELECT id FROM purchasing.post_supplier_return(?)`

// ------------------------------------------------------------------- other --

const SuggestOrders = `SELECT purchasing.generate_suggested_orders(?)::text AS result`

const ListIntercompany = `
SELECT id, link_id, doc_side, transfer_id, legal_entity_id, counterparty_id, doc_no, currency_code, net_amount,
       tax_amount, total, lines, status, created_at
  FROM purchasing.intercompany_documents
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR transfer_id = ?) AND (?::uuid IS NULL OR legal_entity_id = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const RoyaltyBasis = `
SELECT legal_entity_id, registered_name, period, currency_code, sales_count, gross_sales, vat_amount, net_sales_ex_vat
  FROM purchasing.v_franchise_sales_basis
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR legal_entity_id = ?)
   AND period BETWEEN date_trunc('month', COALESCE(?::date, current_date - 365)) AND COALESCE(?::date, current_date)
 ORDER BY period DESC, registered_name LIMIT ? OFFSET ?`
