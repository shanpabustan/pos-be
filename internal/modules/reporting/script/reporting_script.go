// Package script: reporting SQL over the reporting.* summary tables.
package script

// groupCols / groupBy are chosen from a fixed whitelist in the repository.
const salesAgg = `
       sum(qty) AS qty, sum(gross) AS gross, sum(discount_total) AS discount_total, sum(net) AS net,
       sum(tax_total) AS tax_total, sum(line_total) AS line_total, sum(cost_total) AS cost_total,
       sum(net - cost_total) AS margin, sum(returned_qty) AS returned_qty, sum(returned_amount) AS returned_amount
  FROM reporting.daily_sales_summary
 WHERE tenant_id = app.current_tenant_id()
   AND business_date BETWEEN COALESCE(?::date, current_date - 30) AND COALESCE(?::date, current_date)
   AND (?::uuid IS NULL OR location_id = ?)`

var SalesByGroup = map[string]string{
	"day":          `SELECT business_date,` + salesAgg + ` GROUP BY business_date ORDER BY business_date LIMIT ? OFFSET ?`,
	"location":     `SELECT location_id,` + salesAgg + ` GROUP BY location_id ORDER BY line_total DESC LIMIT ? OFFSET ?`,
	"variant":      `SELECT variant_id, max(sku) AS sku, max(name) AS name,` + salesAgg + ` GROUP BY variant_id ORDER BY line_total DESC LIMIT ? OFFSET ?`,
	"day_location": `SELECT business_date, location_id,` + salesAgg + ` GROUP BY business_date, location_id ORDER BY business_date, location_id LIMIT ? OFFSET ?`,
}

const Tenders = `
SELECT t.business_date, t.location_id, t.tender_type_id, tt.code::text AS tender_code, t.currency_code,
       t.payment_count, t.amount, t.amount_local
  FROM reporting.daily_tender_summary t
  JOIN sales.tender_types tt ON tt.tenant_id = t.tenant_id AND tt.id = t.tender_type_id
 WHERE t.tenant_id = app.current_tenant_id()
   AND t.business_date BETWEEN COALESCE(?::date, current_date - 30) AND COALESCE(?::date, current_date)
   AND (?::uuid IS NULL OR t.location_id = ?)
 ORDER BY t.business_date DESC, t.location_id, tt.code LIMIT ? OFFSET ?`

const Stock = `
SELECT s.snapshot_date, s.location_id, s.variant_id, v.sku::text AS sku, s.on_hand, s.reserved, s.on_order, s.stock_value
  FROM reporting.daily_stock_snapshot s
  JOIN catalog.product_variants v ON v.tenant_id = s.tenant_id AND v.id = s.variant_id
 WHERE s.tenant_id = app.current_tenant_id() AND s.snapshot_date = COALESCE(?::date, current_date)
   AND (?::uuid IS NULL OR s.location_id = ?)
 ORDER BY s.stock_value DESC LIMIT ? OFFSET ?`

const Refresh = `SELECT reporting.refresh_daily(?::date, ?::date) AS sales_rows, reporting.snapshot_stock() AS stock_rows`
