# Plan.md — Multi-tenant POS + MMS Database (PostgreSQL)

> The working plan for this repo. Read it with `README.md` before writing any migration.
> Status as of 2026-11-25: **Phases 0–7 are implemented and tested** (162 SQL checks, 134 API smoke checks).
> §13 lists where the build deviates from or adds to this plan.

---

## 0. Context & requirements (decided)

| # | Question | Decision |
|---|---|---|
| 1 | What is MMS? | **Merchandise Management System**: catalog, pricing, purchasing, inventory, replenishment. The POS is the selling front end, and both share one catalog, one price engine and one stock ledger. |
| 2 | Industry | **Dynamic.** An industry-neutral core plus modules switched on per tenant (`platform.tenant_features`). F&B lives in its own module. |
| 3 | Offline POS | **Yes.** Client-generated UUIDv7 IDs, `client_txn_id` so a re-sent sale is ignored, receipt-number blocks reserved per terminal, and incremental sync. |
| 4 | Markets | **PH (BIR) plus multi-country and multi-currency.** Tax and fiscal rules are data, not code. |
| 5 | Lot / serial | **Yes.** `tracking_mode` is `none`, `lot` or `serial`, with FEFO (earliest expiry first) and lot-level cost. |
| 6 | Scale | **Many tenants, size unknown.** Citus-ready keys, time partitioning, no hot rows, and a silo option per tenant. |
| 7 | Hierarchy | **Org tree with inheritance and overrides** (`org.org_units`, ltree) plus `org.org_policies` (strictest wins). One tenant can hold HQ, franchisees and stores. Linked tenants (catalog syndication) come later, only if a customer needs it. |

---

## 1. Architecture decisions (locked; change only deliberately)

1. **Tenancy:** a shared database and shared schema, `tenant_id` on every tenant row, and **RLS** using `app.current_tenant_id()`. Data is hidden when the tenant isn't set. The API connects as `app_user`, which has no `BYPASSRLS`.
2. **Keys:** `PRIMARY KEY (tenant_id, id)`, `id uuid DEFAULT uuidv7()` (PG 18+), and **composite FKs** `(tenant_id, x_id)`. FK checks bypass RLS, so composite FKs are the only thing that stops cross-tenant references.
3. **Two security layers:** RLS enforces tenant isolation everywhere. The **location scope** (`app.location_ids`) is applied as a *restrictive* RLS policy on location-bound transactional tables from Phase 2 onward. Master data is scoped by the app.
4. **Ledgers, not counters:** stock, cash, loyalty, stored value and coupons are append-only ledgers plus projections that can be rebuilt from them.
5. **Immutable transactions:** posted documents are never updated. Corrections are voids, returns or reversing movements.
6. **Snapshots:** sale and PO lines snapshot the name, SKU, price, tax and cost at the time of the transaction.
7. **Dated master data:** prices, tax rates and recipes use `valid_from` / `valid_to` with `EXCLUDE` constraints that prevent overlaps.
8. **Gapless numbering:** `org.document_sequences` with a row lock for online issuance, and `org.sequence_blocks` for offline terminals.
9. **Time:** `timestamptz` in UTC, plus `business_date` (in the location's time zone) on every transactional row.
10. **Partitioning:** large append-only tables are range-partitioned by month on `business_date` or `created_at`. On a partitioned table the PK must include the partition key, e.g. `(tenant_id, business_date, id)`.
11. **Integration:** a transactional outbox, idempotency keys, an external ID mapping table, and `change_seq` with tombstones for sync.

---

## 2. Conventions checklist (every new table)

- [ ] It lives in its domain schema, and `snake_case` plural names are used.
- [ ] `tenant_id uuid NOT NULL`, `id uuid NOT NULL DEFAULT uuidv7()`, `PRIMARY KEY (tenant_id, id)` (partitioned tables add the partition key to the PK).
- [ ] Every FK is composite, `FOREIGN KEY (tenant_id, x_id) REFERENCES s.t (tenant_id, id)`, and has an index on `(tenant_id, x_id)`.
- [ ] Standard columns: `created_at, updated_at, created_by DEFAULT app.current_user_id(), updated_by, version`. Synced master data also gets `change_seq bigint NOT NULL DEFAULT 0`. Append-only tables keep only `created_at` / `created_by`.
- [ ] Enumerations use `CHECK (col IN (...))`, never `ENUM` types.
- [ ] Money is `numeric(19,4)` plus a currency, and quantity is `numeric(18,4)`.
- [ ] The table ends with `SELECT app.register_table('schema.table');` (grants, RLS, touch trigger, change_seq trigger).
- [ ] Location-bound transactional tables also get `SELECT app.enable_location_scope('schema.table', 'location_id');` (built in Phase 2).
- [ ] Owned master data gets an `owner_org_unit_id` and a `org.tg_enforce_policy('<resource>', 'create')` trigger.
- [ ] The Down section drops everything the Up section created, in reverse order.
- [ ] Tests are added to `tests/verify_phaseN.sql`, run as `app_user` inside `BEGIN … ROLLBACK`.
- [ ] `docs/ERD.md` is updated, and `COMMENT ON TABLE` is added for any table that isn't obvious.

---

## 3. Status

| Phase | Scope | Migrations | Status |
|---|---|---|---|
| 0 | Foundation, platform, org hierarchy, IAM, RLS | 00001–00004 | ✅ done, tested |
| 1 | Finance/FX, tax and fiscal, catalog, pricing | 00005–00007 | ✅ done, tested (35/35) |
| 2 | Inventory: ledger, balances, lots/serials, adjustments, transfers, counts, replenishment, location-scope RLS | 00008–00010 | ✅ done, tested (37/37) |
| 3 | Sales/POS: customers (minimal), tenders, shifts/cash, sales, payments, returns, fiscal counters, offline sync, outbox (minimal) | 00011–00014 | ✅ done, tested (36/36) |
| 4 | Purchasing, inter-company, CRM/loyalty, stored value | 00015–00017 | ✅ done, tested (20/20) |
| 5 | Integration (webhooks, idempotency, external refs, tombstones, imports) and audit | 00018–00019 | ✅ done, tested (11/11) |
| 6 | Hardening: partition automation, reporting tables, indexes, load tests, data dictionary | 00020 | ✅ done, tested (9/9) |
| 7 | (Optional) F&B module: tables, open tabs, kitchen tickets | 00021 | ✅ done, tested (14/14) |
| 9 | Subscription control: plan pricing/trial/grace, limits enforced (stores, terminals, modules), add-ons and per-tenant overrides, lifecycle job, manual payments, history, tenant settings and usage from the console, dashboard | 00024 | ✅ done, tested (16/16) |
| 8 | Platform console: super admins, tenant provisioning, support sessions, POS device pairing, PIN sign-in; site products (per-site assortment API, closed-assortment mode); offline PIN roster | 00022–00023 | ✅ done, tested (18/18) |

Numbering is a guide. Keep migrations small and one domain per file.

---

## 4. Completed work (Phases 0–1): reference

Schemas: `app, ref, platform, org, iam, finance, tax, catalog, pricing` (56 tables, 49 under RLS).

Key functions you will reuse:

| Function | Purpose |
|---|---|
| `app.current_tenant_id()`, `app.current_user_id()`, `app.current_location_ids()`, `app.location_scope_is_all()` | Read the session context |
| `app.register_table(regclass, rls bool)` | Standard grants, RLS and triggers |
| `app.tg_tree_path()` / `app.tg_tree_cascade()` | Generic ltree tree maintenance |
| `org.ancestors_of(org_unit)`, `org.is_ancestor_or_self(a, b)` | Walk the tree |
| `org.effective_policy(org_unit, resource)` | Strictest-wins policy, plus `lock_depth` |
| `org.tg_enforce_policy(resource, 'create'/'override', col)` | Write-time policy guard (raises 42501) |
| `org.next_document_number(seq)`, `org.reserve_sequence_block(seq, terminal, n)` | Gapless numbering, online and offline |
| `iam.accessible_location_ids(membership)`, `iam.has_permission(m, perm, org_unit)` | Location scope and RBAC |
| `finance.rate_at(from, to, type, at)` | FX lookup, direct or inverse |
| `tax.rates_for(jurisdiction, tax_category, date)` | Tax rates, walking up parent jurisdictions |
| `catalog.effective_variant(org_unit, variant)` | Visibility and assortment overrides |
| `catalog.convert_qty(product, qty, from_uom, to_uom)` | Packaging and same-class UoM conversion |
| `pricing.resolve_price(location, variant, uom, qty, channel, cust_group, currency, at)` | Price inheritance with locks |

Deferred FKs to add later:
- `pricing.price_list_assignments.customer_group_id` → `crm.customer_groups` (Phase 3)
- `pricing.promotion_assignments.customer_group_id` → `crm.customer_groups` (Phase 3)
- `pricing.coupons.issued_to_customer_id` → `crm.customers` (Phase 3)
- `inventory.replenishment_rules.preferred_supplier_id` → `purchasing.suppliers` (Phase 4)
- `iam.tenant_memberships.default_location_id` already has its FK; nothing to do.

---

## 5. Phase 2 — Inventory (NEXT)

**Goal:** a single stock ledger that every module posts through, with lot, serial and cost support and location-scoped security.

### 00008_inventory_core.sql
- **Helper `app.enable_location_scope(tbl regclass, col text)`** creates a **RESTRICTIVE** policy:
  `USING (app.location_scope_is_all() OR <col> = ANY (app.current_location_ids()))`
  It is combined with the tenant policy (AND). Add it to `00008` (or to a new `app` migration).
- `inventory.reason_codes`: tenant-defined reasons for adjustments (damage, theft, expiry, sampling, found) with a `direction` (`in`, `out` or `both`) and a GL hint.
- `inventory.stock_lots`: `variant_id, lot_no, expiry_date, manufactured_on, supplier_id (FK in Phase 4), unit_cost, currency, status (active/quarantine/expired/recalled)`, unique `(tenant_id, variant_id, lot_no)`.
- `inventory.serial_numbers`: `variant_id, serial_no, lot_id, status (in_stock/reserved/sold/returned/scrapped/in_transit), current_location_id, last_movement_id`, unique `(tenant_id, variant_id, serial_no)`.
- **`inventory.stock_movements`**: append-only, **PARTITION BY RANGE (business_date)** monthly.
  - Columns: `tenant_id, business_date, id, location_id, variant_id, lot_id, serial_id, qty numeric(18,4) (signed, base UoM), uom_id, qty_in_uom, unit_cost, total_cost, currency, movement_type CHECK (sale, sale_return, receipt, supplier_return, transfer_out, transfer_in, adjustment, count_variance, production_in, production_out, recipe_consumption, reservation…), source_doc_type, source_doc_id, source_line_id, reason_code_id, occurred_at, created_at, created_by`.
  - PK `(tenant_id, business_date, id)`. Indexes: `(tenant_id, location_id, variant_id, business_date)`, `(tenant_id, source_doc_type, source_doc_id)`.
  - No FKs to source documents (polymorphic reference). Do keep FKs to location, variant and lot.
  - Revoke `UPDATE` and `DELETE` from `app_user`, so the table is append-only by privilege.
- **`inventory.stock_balances`**: the projection.
  - `location_id, variant_id, lot_id NULL, on_hand, reserved, available GENERATED (on_hand - reserved), on_order, avg_cost, last_movement_at`.
  - `UNIQUE NULLS NOT DISTINCT (tenant_id, location_id, variant_id, lot_id)`.
- **`inventory.post_movement(...)`**: the only write path. Within one statement or transaction it inserts the movement, upserts the balance with `INSERT … ON CONFLICT … DO UPDATE SET on_hand = on_hand + EXCLUDED.on_hand`, and recalculates moving-average cost on inbound movements.
  - Respect the tenant setting `inventory.allow_negative_stock`; when it's false, raise on a negative result.
  - Serial items: qty must be ±1 and the serial status is updated.
- `inventory.ensure_partitions(p_months_ahead int)`: creates monthly partitions plus a DEFAULT partition (or document how to set up `pg_partman`).
- Location scope: `stock_movements`, `stock_balances`, `serial_numbers` (on `current_location_id`).

### 00009_inventory_documents.sql
- `inventory.stock_adjustments` and `_lines`: `draft → posted → (reversed)`; posting calls `post_movement` per line.
- `inventory.stock_transfers` and `_lines`: `draft → shipped → partially_received → received / cancelled`.
  - Shipping moves stock *source → in-transit location* (`location_type = 'virtual_transit'`, one per legal entity or tenant).
  - Receiving moves stock *in-transit → destination*. Lines record shipped and received quantities; any shortfall becomes a variance adjustment.
  - Flag `is_intercompany` (computed by comparing the source and destination `legal_entity_id`). Inter-company documents themselves come in Phase 4.
- `inventory.stock_counts` and `_lines`: `count_type (full/cycle/spot)`, `snapshot_at`, a frozen system qty per line, counted qty, variance, and status `draft → counting → review → posted`.
  - Posting writes `count_variance` movements, adjusted for movements made after `snapshot_at`.
- `inventory.stock_reservations`: holds for e-commerce, layaway and open tabs: `qty, expires_at, source_doc`. They maintain `stock_balances.reserved`.

### 00010_inventory_replenishment.sql
- `inventory.replenishment_rules`: per **org node** (inherited like assortments, nearest wins) × variant. Columns: `min_qty, max_qty, reorder_point, reorder_qty, safety_stock, review_cycle_days, preferred_supplier_id (FK in Phase 4), source_location_id (for transfer-based replenishment)`.
- `inventory.effective_replenishment(location, variant)` resolves the rule for a location.
- `inventory.fefo_allocate(location, variant, qty)` returns the lots to consume, earliest expiry first.
- View `inventory.v_expiring_lots(days)`.

### Phase 2 tests (`tests/verify_phase2.sql`)
- Ledger = balance: `SUM(movements.qty)` per key equals `stock_balances.on_hand`.
- Moving-average cost after two receipts at different costs.
- Negative stock is blocked when the setting is false and allowed when true.
- A serial can't be sold twice, and its status follows its movements.
- Transfer: shipped stock sits in in-transit, and partial receipt leaves the correct remainder in transit.
- Count: a variance is posted, and a sale made after `snapshot_at` doesn't distort the variance.
- FEFO picks the earliest expiry first and skips expired or quarantined lots.
- Location-scope RLS: a session scoped to STORE_014 can't see STORE_001 balances.
- `app_user` can't UPDATE or DELETE `stock_movements`.
- Concurrency (manual): two psql sessions posting to the same balance row lose no updates.

**Acceptance:** all tests pass, down migrations are clean, and `ensure_partitions` creates the next 3 months.

---

## 6. Phase 3 — Sales / POS

### 00011_crm_min.sql (moved forward from Phase 4: sales needs customers)
- `crm.customer_groups` and `crm.customers`:
  - `customer_no` comes from `document_sequences`.
  - `name, phone, email (citext), birth_date, tax_id, addresses jsonb`.
  - `consent jsonb` (Data Privacy Act / GDPR), `home_location_id`, `customer_group_id`, `status`.
- Add the deferred FKs from pricing (§4).

### 00012_sales_setup.sql
- `sales.tender_types`: `code, name, kind (cash, card, ewallet, bank_transfer, gift_card, store_credit, voucher, loyalty_points, on_account), currency_code NULL (NULL = any), requires_reference, opens_drawer, allows_change, is_foreign_currency`.
- `sales.location_tenders`: which tenders are enabled per org node (inherited).
- `sales.cash_sessions` (shift or till): `terminal_id, location_id, opened_by, opened_at, opening_float, closed_by, closed_at, expected_cash, counted_cash, variance, status (open/closed/reconciled), business_date`. Only one open session per terminal (partial unique index).
- `sales.cash_movements`: an append-only ledger of `pay_in, pay_out, drop, float, sale_cash, refund_cash` per session and currency.
- `sales.cash_counts`: denomination breakdown in jsonb at close.
- `sales.terminal_fiscal_counters`: one row per terminal.
  - Fields: `accumulated_grand_total` (never resets), `last_invoice_no`, `z_counter`, `last_z_at`, `reset_counter`.
  - Updated inside `post_sale`, so there's one hot row per terminal, which is acceptable.
- `sales.z_readings` and `sales.x_readings`: immutable snapshots of totals per terminal and business date (gross, VAT buckets, discounts by type, voids, returns, tender totals, beginning and ending invoice numbers, the accumulated grand total before and after).

### 00013_sales_core.sql
- `sales.client_txn_registry`: `(tenant_id, client_txn_id) PK`, **not partitioned**. It provides global offline de-duplication, because unique constraints on a partitioned table must include the partition key. Insert into it first and return the existing `sale_id` on conflict.
- **`sales.sales`** (PARTITION BY RANGE `business_date`):
  - Ids and links: `id, business_date, location_id, terminal_id, cash_session_id, cashier_membership_id, customer_id, channel (pos/ecommerce/marketplace/delivery/b2b), doc_type (sales_invoice/receipt), doc_no, client_txn_id, status (completed/voided)`.
  - Money: `currency_code, base_currency, fx_rate, subtotal, discount_total, tax_total, total, rounding, total_base`.
  - Fiscal and context: `vatable_sales, vat_exempt_sales, zero_rated_sales, vat_amount` (from tax buckets), `price_list_id`, `is_offline, captured_at (device time), synced_at, void_reason, voided_by, voided_at`.
  - PK `(tenant_id, business_date, id)`. Unique `(tenant_id, business_date, terminal_id, doc_no)`.
- `sales.sale_lines`:
  - Structure: `line_no, parent_line_id` (modifiers and bundle components).
  - Item snapshot: `variant_id, sku, name, uom_id, qty, qty_base, lot_id, serial_id`.
  - Pricing: `unit_price, price_list_item_id, price_override_by, gross, discount_total, net, tax_category_id, tax_total, line_total`.
  - Cost and revenue: `unit_cost, cost_total, revenue_share_pct`.
  - Partitioned the same way as `sales.sales`, with a composite FK to the sale using `business_date`.
- `sales.sale_line_discounts`: `discount_type_id or promotion_id or coupon_id, amount, basis, approved_by, captured jsonb` (SC/PWD ID and name).
- `sales.sale_taxes`: per sale × tax rate: `taxable_base, tax_amount, report_bucket`.
- `sales.sale_payments`: `tender_type_id, currency, amount, fx_rate, amount_base, change_given, reference, card_last4, auth_code, status (captured/voided/refunded)`.

### 00014_sales_posting.sql
- **`sales.post_sale(payload jsonb)`**: the single entry point for online and offline sales. In one transaction it:
  1. Checks the idempotency registry.
  2. Assigns `doc_no` (or validates that an offline number lies within the terminal's active block).
  3. Inserts the header, lines, discounts, taxes and payments.
  4. Expands `inventory_mode`: `stocked` → the variant itself; `components` → bundle components; `recipe` → the active recipe's components multiplied by quantity (plus waste); modifier options with a variant → their variant.
  5. Calls `inventory.post_movement` with `movement_type = 'sale'`, using FEFO when a lot isn't given.
  6. Posts cash movements for cash tenders.
  7. Updates `terminal_fiscal_counters`.
  8. Inserts an `integration.outbox_events` row with `sale.completed`.
- **`integration.outbox_events`** (minimal, created here): `id, aggregate_type, aggregate_id, event_type, payload jsonb, created_at, published_at NULL`, partitioned monthly. Phase 5 adds the relay tables.
- `sales.void_sale(id, reason)`: same business date and session only. It reverses the movements and records the void in the fiscal counters.
- `sales.sale_returns` and `_lines`: link to the original sale line, enforce returned qty ≤ sold qty − already returned, refund tenders, post `sale_return` movements, and use their own `doc_type`/sequence.
- `sales.terminal_sync_batches`: an upload log of `terminal_id, batch_id, received_at, item_count, accepted, duplicates, rejected, errors jsonb`.
- Location scope on every sales table.

### Phase 3 tests
- The same `client_txn_id` posted twice gives one sale and returns the same id.
- A sale posted on a block number outside the terminal's active block is rejected.
- Bundle, recipe and modifier sales produce the right component movements.
- SC discount: 20% off the VAT-exclusive price, VAT-exempt, ID captured, and VAT buckets correct.
- Multi-currency: a USD cash tender with change given in PHP; base amounts reconcile.
- Void restores stock and is counted in the fiscal counters; the accumulated grand total never decreases.
- A return can't exceed the sold quantity.
- A Z-reading's totals equal the aggregate of that day's sales.
- Cash session: expected cash = float + cash sales − cash refunds + pay-ins − pay-outs − drops.

---

## 7. Phase 4 — Purchasing, inter-company, CRM/loyalty, stored value

### 00015_purchasing.sql
- `purchasing.suppliers` (owner node and policy), `supplier_contacts`, and `supplier_items` (`supplier_sku, purchase_uom_id, cost, currency, lead_time_days, moq, pack_multiple, is_preferred, valid_from/to`).
- `purchasing.purchase_orders` and `_lines`:
  - Header: `legal_entity_id, ship_to_location_id, supplier_id, currency, fx_rate, status (draft → submitted → approved → sent → partially_received → received → closed / cancelled), approved_by, expected_at, doc_no`.
  - Lines: ordered, received and cancelled quantities.
  - Approval thresholds go in tenant settings or an `approval_rules` table.
- `purchasing.goods_receipts` and `_lines`: against a PO or standalone. They capture lot number, expiry and serials, post `receipt` movements at landed unit cost, and update `on_order`.
- `purchasing.supplier_returns` and `_lines`: post `supplier_return` movements.
- `purchasing.generate_suggested_orders(org_unit)`: reads `effective_replenishment`, balances, `on_order` and lead times, and writes draft POs grouped by preferred supplier. Transfer-sourced rules generate draft transfers instead.
- Add the deferred FKs (`replenishment_rules.preferred_supplier_id`, `stock_lots.supplier_id`).

### 00016_intercompany.sql
- `purchasing.intercompany_links`: when a transfer crosses legal entities, it creates a linked sale-side document (the seller entity's invoice) and purchase-side document (the buyer's receipt) using a transfer price from a dedicated price list (`list_type = 'wholesale'`).
- Royalty and fee basis view: sales by franchise legal entity and period.

### 00017_crm_loyalty_stored_value.sql
- `crm.loyalty_programs` (earn/burn rules in jsonb, currency, expiry policy), `crm.loyalty_accounts`, and `crm.loyalty_ledger` (append-only `earn/redeem/expire/adjust`, with the source document).
- `sales.stored_value_accounts` (gift cards, store credit) and `sales.stored_value_ledger` (append-only). The tender kinds `gift_card` and `store_credit` post here.
- Coupon redemptions are derived from `sale_line_discounts`, so there's no counter row.

### Phase 4 tests
- Partial receipts update the PO status and `on_order`, and receipts at different costs change the average cost.
- Suggested-order quantities are correct for the min/max/reorder point, lead time and pack multiple.
- An inter-company transfer creates both documents with matching amounts.
- The loyalty ledger balance equals its projection, and expiry works.

---

## 8. Phase 5 — Integration & audit

### 00018_integration.sql
- The relay reads `outbox_events WHERE published_at IS NULL ORDER BY id FOR UPDATE SKIP LOCKED LIMIT n` (a Go worker) and publishes to webhooks, a queue or Redis streams.
- `integration.webhook_subscriptions` (`event_types[], url, secret_hash, org_unit_scope, status`) and `integration.webhook_deliveries` (attempts, next_retry_at with exponential backoff, response code, partitioned).
- `integration.idempotency_keys`: `(tenant_id, key) PK, request_hash, response_status, response_body jsonb, created_at, expires_at`. A cleanup job removes expired keys.
- `integration.external_refs`: `entity_type, entity_id, system, external_id, metadata`, with unique `(tenant_id, system, entity_type, external_id)` and `(tenant_id, system, entity_type, entity_id)`.
- `integration.sync_tombstones`: written by a generic trigger on hard-deletable join tables (`role_permissions, product_modifier_groups, variant_option_values, promotion_targets…`), carrying `change_seq`.
- `integration.import_jobs` and `import_job_errors`: bulk CSV/XLSX imports of products, prices and opening stock.

### 00019_audit.sql
- `audit.audit_log` (partitioned monthly): `occurred_at, actor_user_id, actor_api_client_id, ip, device/terminal_id, action, entity_type, entity_id, before jsonb, after jsonb, request_id`.
- `app.tg_audit()` generic trigger, attached to sensitive tables: prices, discount types, promotions, policies, roles, role permissions, memberships, tax rates, fiscal profiles, document sequences, terminals.
- App-level audit for business events such as voids, price overrides and drawer opens, which come from the sales tables themselves.

---

## 9. Phase 6 — Hardening & reporting

- Partition automation with `pg_partman` (or a cron calling `ensure_partitions`), plus a retention and archiving policy (detach after N months and move to cold storage).
- A `reporting` schema:
  - `daily_sales_summary` (per tenant × location × business_date × variant), `daily_tender_summary`, `daily_stock_snapshot`.
  - Incremental refresh functions driven by the outbox or `business_date`.
  - Read-replica guidance.
- Index review with `pg_stat_statements` under load, and covering indexes for the POS hot paths (barcode lookup, price resolution, balance lookup).
- Load tests: `pgbench` custom scripts for `post_sale` and `post_movement`, with targets set from real tenant estimates.
- A Citus readiness query: assert every tenant table has `tenant_id` first in its PK and in every FK.
- A data dictionary generator script (from `COMMENT ON` + `information_schema`), and the full ERD regenerated.
- Security review: grants audit, `SECURITY DEFINER` audit (there are none today), RLS coverage query (in the README), and secrets.

## 10. Phase 7 — F&B module (optional, `fnb` schema)
- `fnb.dining_areas`, `fnb.tables` (capacity, status), `fnb.orders` (open tabs: dine-in / takeout / delivery, covers, server) which convert to `sales.sales` at payment, `fnb.order_items` (course, fire status), `fnb.kitchen_stations`, `fnb.kitchen_tickets` and items (routing by category), and `fnb.reservations`.
- Stock is reserved while the tab is open (`inventory.stock_reservations`) and consumed at payment.

## 10b. Phase 8 — Platform console (`00022_platform_console.sql`)
- `platform.platform_admins` (super_admin | support | billing) and an append-only `platform.admin_audit`
  (`subject_tenant_id` is a reference, not ownership: the table is platform-level, never RLS-scoped).
- `platform.provision_tenant(jsonb)`: one transaction creates the tenant, subscription and features, the owner
  (new or existing user), root + legal entity, tax jurisdiction/categories/rates (country default VAT), the PH
  BIR profile and SC/PWD discounts (PH only), 6 template roles, UoMs, a root price list, tenders, reason codes,
  tenant-level numbering, settings, and optionally the first store and terminal.
- `platform.open_support_session` / `end_support_session`: a flagged membership (`is_platform_support`) with a
  time-boxed all-permission role at the root. Support memberships never appear at login and cannot refresh;
  `platform.support_sessions` is visible to the tenant (RLS).
- `org.ensure_terminal_sequences(terminal)`: per-terminal `sales_invoice` + `sales_return` numbering; the org
  module calls it on terminal creation.
- `iam.terminal_pairing_codes` (sha256 of a one-time 8-character code, 15 minutes) and `iam.terminal_devices`
  (hashed device key, one live device per terminal). PINs use the existing `iam.pos_credentials` (lockout after
  5 failures for 15 minutes).
- `00023_site_products_offline.sql`: `catalog.effective_variant` reads tenant setting `catalog.ranged_by_default`
  (false = closed assortment, products carried only where ranged); `catalog.site_products(location)` and
  `catalog.availability_changes(location, since, limit)` for the Back Office and POS; `iam.offline_roster(location)`
  (PIN holders allowed at a site, their argon2id PIN hash and site permissions) for offline sign-in.

---

## 11. Open decisions

All of these were implemented with the default shown, except partitioning (see §13).

| Topic | Default if undecided |
|---|---|
| Costing for untracked items | Moving average per location; lot items use the lot's cost |
| In-transit location granularity | One `virtual_transit` location per legal entity |
| Offline sale with a price changed since the last sync | Accept the device price; flag `price_mismatch` in the sync batch |
| Negative stock default | Allowed (`inventory.allow_negative_stock = true`), reported as an exception |
| Tax rounding | Per line, half-up to the currency's minor units; rounding difference on the header |
| Partitioning tool | `pg_partman` if available on your host (RDS/Cloud SQL support it); otherwise `ensure_partitions()` via cron |
| Event transport | Start with outbox + Go poller → webhooks / Redis Streams; consider Kafka/NATS later |

---

## 13. As built: deviations and additions

**Verification.** Migrations, seeds and suites run against PostgreSQL 17 with a `uuidv7()` shim (no PG 18
host was available). Production still targets PG 18 (native `uuidv7()`); nothing else is PG 18-specific.

Run everything: `scripts/run_local.sh`, then `seed/01_demo_seed.sql` and `seed/02_operational_seed.sql`, then
`tests/verify_phase0_1.sql` … `tests/verify_phase7.sql` as `app_user`.

| Area | As built |
|---|---|
| Partitioning | `app.ensure_monthly_partitions()` (with a DEFAULT partition) and `app.run_partition_maintenance()` for cron as the owner (`scripts/partition_maintenance.sql`). Retention via `app.detach_partitions_older_than()`. `pg_partman` was not used. |
| Location scope | `app.enable_location_scope(tbl, VARIADIC cols)`: a row is visible when any listed column is in scope. Virtual locations (in-transit, damaged, quarantine) are visible to every scoped user, so a store clerk can ship into transit. |
| Posting guard | Documents are editable only in `draft`; posting functions run under a transaction-local, nestable `app.begin_posting()` flag. Posted sales rows are immutable (`app.tg_immutable`). |
| Stock | Added movement types `opening_balance`, `sale_void`, `transfer_variance`. Direction is enforced per type. Lot and serial stock can never go negative, regardless of the tenant setting. Serial numbers start as `registered`. `inventory.post_movement_fefo()` picks lots for outbound movements. `inventory.consume_variant()` expands bundles, recipes and modifiers. |
| Counts | Variance = counted − frozen system qty. Posting the delta keeps sales made after the snapshot. |
| Transfers | The in-transit location is created automatically, one per legal entity. |
| Sales | `sales.price_line()` is the tax engine (inclusive or exclusive prices, compound and fixed taxes, SC/PWD VAT exemption, capture fields, approvals through `iam.has_permission`). Promotion amounts are computed by the POS and validated by the server (active, assigned to the location, coupon limits, stacking). There is no server-side promotion engine yet. |
| X/Z readings | One table, `sales.fiscal_readings` (`reading_type` x or z), with views `sales.x_readings` and `sales.z_readings`. |
| Phase 4 hooks | `sales.post_sale` calls `sales.hook_capture_stored_value` and `sales.hook_after_sale`. Both are stubs in 00014 and are replaced by 00017 (loyalty earn/reverse, gift card, store credit, points). Earning points requires the `loyalty` module. |
| Inter-company | `purchasing.intercompany_documents` (a seller invoice and a buyer receipt with a shared `link_id`), created by a trigger when an inter-company transfer ships. Priced from the buyer's `b2b` (wholesale) list, else at cost. |
| Integration | Webhook secrets are stored encrypted with the template's `SECRET_KEY`. The relay and sender live in `cmd/worker` (outbox → deliveries → signed POST, exponential backoff, dead after 10 attempts). Imports are CSV only (products, prices, opening stock, customers). |
| Audit | `app.tg_audit()` records changed columns only. The API sets `app.request_id`, `app.client_ip`, `app.api_client_id` and `app.terminal_id` per transaction. |
| F&B | Tabs reserve stocked items and release them as `consumed` at payment, which goes through `sales.post_sale`. Split bills are not built yet. |

**Not built yet:**
- POS PIN login
- user invitation / tenant onboarding API
- server-side promotion engine
- split bills
- XLSX imports
- gift-card sale as a product (cards are issued through the API)

---

## 12. Working in VS Code

**Local Postgres 18 (Docker):**
```bash
docker run -d --name posmms-pg -e POSTGRES_HOST_AUTH_METHOD=trust -p 5433:5432 postgres:18
export PGHOST=localhost PGPORT=5433
scripts/run_local.sh            # roles + fresh DB + all Up migrations
psql -U postgres -d posmms -f seed/01_demo_seed.sql
psql -U app_user -d posmms -f tests/verify_phase0_1.sql   # expect: ALL TESTS PASSED
scripts/run_local.sh down       # also verifies Down sections
```

**With goose:** `goose -dir migrations postgres "host=localhost port=5433 user=app_owner dbname=posmms sslmode=disable" up`

**Recommended extensions:** a PostgreSQL client (e.g. SQLTools with the PostgreSQL driver), a Mermaid preview, and EditorConfig.

**Per-phase workflow:**
1. Create a branch `phase-N-<domain>`.
2. Write the migration(s) following the §2 checklist.
3. Add to `seed/` if new demo data is needed.
4. Write `tests/verify_phaseN.sql` (copy the helper functions from the Phase 0–1 test file).
5. Run up → seed → tests → down → up again.
6. Update `docs/ERD.md`, the README's function table, and this file's status table (§3).

**Prompt for an AI assistant (Copilot / Claude Code) in this repo:**
> Read `Plan.md` and `README.md`. Implement Phase N exactly as specified in Plan.md §N, following the conventions checklist in §2 (composite tenant keys and FKs, `app.register_table`, goose Up/Down, CHECK instead of ENUM). Reuse the existing helper functions listed in §4. Add `tests/verify_phaseN.sql` in the same style as `tests/verify_phase0_1.sql`, run it against local Postgres 18 via `scripts/run_local.sh`, and fix until it passes. Do not modify already-applied migrations; add new ones.

**Rule:** once a migration has been applied in any shared environment, never edit it. Add a new migration instead.
