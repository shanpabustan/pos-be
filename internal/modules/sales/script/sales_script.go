// Package script: sales SQL. All posting goes through the DB functions
// (sales.post_sale, void_sale, post_return, sync_batch, generate_reading).
package script

const tenderCols = `id, code::text AS code, name, kind, currency_code, requires_reference, opens_drawer,
       allows_change, is_foreign_currency, sort_order, status, version`

const ListTenders = `SELECT ` + tenderCols + ` FROM sales.tender_types
 WHERE tenant_id = app.current_tenant_id() ORDER BY sort_order, code`

const EffectiveTenders = `SELECT ` + tenderCols + ` FROM sales.effective_tenders(?)`

const InsertTender = `
INSERT INTO sales.tender_types (tenant_id, code, name, kind, currency_code, requires_reference, opens_drawer,
                                allows_change, is_foreign_currency, sort_order)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING ` + tenderCols

const UpsertLocationTender = `
INSERT INTO sales.location_tenders (tenant_id, org_unit_id, tender_type_id, is_enabled, sort_order)
VALUES (app.current_tenant_id(), ?, ?, ?, ?)
ON CONFLICT (tenant_id, org_unit_id, tender_type_id)
DO UPDATE SET is_enabled = EXCLUDED.is_enabled, sort_order = EXCLUDED.sort_order
RETURNING id`

// Terminal -> its location (for scope checks before posting).
const TerminalLocation = `SELECT location_id AS id FROM org.terminals WHERE tenant_id = app.current_tenant_id() AND id = ?`

// ---------------------------------------------------------- cash sessions --

const sessionCols = `s.id, s.terminal_id, s.location_id, s.business_date, s.currency_code, s.opened_by, s.opened_at,
       s.opening_float, s.closed_at, s.expected_cash, s.counted_cash, s.variance, s.status, s.notes,
       sales.expected_cash(s.id) AS expected_now`

const ListSessions = `SELECT ` + sessionCols + ` FROM sales.cash_sessions s
 WHERE s.tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR s.terminal_id = ?) AND (?::uuid IS NULL OR s.location_id = ?)
   AND (?::text IS NULL OR s.status = ?)
 ORDER BY s.opened_at DESC LIMIT ? OFFSET ?`

const GetSession = `SELECT ` + sessionCols + ` FROM sales.cash_sessions s
 WHERE s.tenant_id = app.current_tenant_id() AND s.id = ?`

const SessionMovements = `
SELECT id, currency_code, movement_type, amount, reason, source_doc_type, source_doc_id, created_at
  FROM sales.cash_movements WHERE tenant_id = app.current_tenant_id() AND cash_session_id = ?
 ORDER BY created_at, id`

const OpenSession = `SELECT id FROM sales.open_cash_session(?, ?, ?)`
const CashOp = `SELECT id FROM sales.cash_operation(?, ?, ?, ?, ?)`
const CloseSession = `SELECT id FROM sales.close_cash_session(?, ?, ?::jsonb, ?)`

// ------------------------------------------------------------------ sales --

const PostSale = `SELECT sales.post_sale(?::jsonb)::text AS result`
const PostReturn = `SELECT sales.post_return(?::jsonb)::text AS result`
const VoidSale = `SELECT id FROM sales.void_sale(?, ?, ?)`

// Partition key lookup for a sale id (via the de-duplication registry).
const SaleDate = `SELECT business_date::text AS result FROM sales.client_txn_registry
 WHERE tenant_id = app.current_tenant_id() AND doc_id = ? AND doc_kind = 'sale'`

const saleCols = `id, business_date, location_id, terminal_id, cash_session_id, cashier_membership_id, customer_id,
       channel, doc_type, doc_no, client_txn_id, status, currency_code, subtotal, discount_total, tax_total, total,
       total_base, paid_total, change_total, vatable_sales, vat_exempt_sales, zero_rated_sales, vat_amount,
       cost_total, is_offline, price_mismatch, captured_at, void_reason, voided_at, created_at`

const ListSales = `SELECT ` + saleCols + ` FROM sales.sales
 WHERE tenant_id = app.current_tenant_id()
   AND business_date BETWEEN COALESCE(?::date, current_date - 7) AND COALESCE(?::date, current_date + 1)
   AND (?::uuid IS NULL OR location_id = ?) AND (?::uuid IS NULL OR terminal_id = ?)
   AND (?::uuid IS NULL OR customer_id = ?) AND (?::text IS NULL OR status = ?)
   AND (?::text IS NULL OR doc_no = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const GetSale = `SELECT ` + saleCols + ` FROM sales.sales
 WHERE tenant_id = app.current_tenant_id() AND business_date = ?::date AND id = ?`

const SaleLines = `
SELECT l.id, l.line_no, l.parent_line_id, l.line_type, l.variant_id, l.sku, l.name, l.uom_id, l.qty, l.unit_price,
       l.price_mismatch, l.gross, l.discount_total, l.net, l.tax_bucket, l.tax_total, l.line_total, l.cost_total,
       l.lot_id, l.serial_id,
       COALESCE((SELECT sum(r.qty) FROM sales.sale_return_lines r
                  WHERE r.tenant_id = l.tenant_id AND r.original_line_id = l.id), 0) AS returned_qty
  FROM sales.sale_lines l
 WHERE l.tenant_id = app.current_tenant_id() AND l.business_date = ?::date AND l.sale_id = ?
 ORDER BY l.line_no`

const SaleDiscounts = `
SELECT sale_line_id, discount_type_id, promotion_id, coupon_id, code, amount, tax_effect, captured
  FROM sales.sale_line_discounts
 WHERE tenant_id = app.current_tenant_id() AND business_date = ?::date AND sale_id = ?`

const SaleTaxes = `
SELECT tax_code, rate, report_bucket, taxable_base, tax_amount FROM sales.sale_taxes
 WHERE tenant_id = app.current_tenant_id() AND business_date = ?::date AND sale_id = ?`

const SalePayments = `
SELECT line_no, tender_type_id, tender_kind, currency_code, amount, fx_rate, amount_local, change_given,
       reference, card_last4, status
  FROM sales.sale_payments
 WHERE tenant_id = app.current_tenant_id() AND business_date = ?::date AND sale_id = ? ORDER BY line_no`

const returnCols = `id, business_date, location_id, terminal_id, original_sale_id, original_business_date, doc_no,
       reason, currency_code, refund_total, tax_total, created_at`

const GetReturn = `SELECT ` + returnCols + ` FROM sales.sale_returns WHERE tenant_id = app.current_tenant_id() AND id = ?`

const ListReturns = `SELECT ` + returnCols + ` FROM sales.sale_returns
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR original_sale_id = ?) AND (?::uuid IS NULL OR location_id = ?)
 ORDER BY created_at DESC LIMIT ? OFFSET ?`

const ReturnLines = `
SELECT original_line_id, variant_id, qty, refund_amount, tax_amount, restock
  FROM sales.sale_return_lines WHERE tenant_id = app.current_tenant_id() AND return_id = ?`

// -------------------------------------------------------- sync and fiscal --

const SyncBatch = `
SELECT id, terminal_id, batch_id, received_at, item_count, accepted, duplicates, rejected, errors, results
  FROM sales.sync_batch(?, ?, ?::jsonb)`

const FiscalCounters = `
SELECT terminal_id, accumulated_grand_total, last_invoice_no, last_return_no, sales_count, void_count, void_amount,
       return_count, return_amount, z_counter, last_z_at
  FROM sales.terminal_fiscal_counters WHERE tenant_id = app.current_tenant_id() AND terminal_id = ?`

const readingCols = `id, reading_type, terminal_id, business_date, cash_session_id, reading_no, currency_code,
       beginning_invoice_no, ending_invoice_no, sales_count, gross_sales, discount_total, net_sales, vatable_sales,
       vat_exempt_sales, zero_rated_sales, vat_amount, void_count, void_amount, return_count, return_amount,
       discounts_by_type, tenders, agt_before, agt_after, generated_at`

const GenerateReading = `SELECT ` + readingCols + ` FROM sales.generate_reading(?, ?, ?::date, ?)`

const ListReadings = `SELECT ` + readingCols + ` FROM sales.fiscal_readings
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR terminal_id = ?) AND (?::text IS NULL OR reading_type = ?)
   AND business_date BETWEEN COALESCE(?::date, current_date - 31) AND COALESCE(?::date, current_date + 1)
 ORDER BY generated_at DESC LIMIT ? OFFSET ?`

const CountCashiers = `SELECT count(DISTINCT id) FROM iam.tenant_memberships
 WHERE tenant_id = app.current_tenant_id() AND id = ANY (?::uuid[]) AND NOT is_platform_support`
