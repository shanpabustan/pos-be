# POS + MMS — Multi-tenant PostgreSQL schema

**Status: Phases 0–7 implemented.** Foundation, org and IAM, tax and catalog, pricing, inventory, sales/POS,
purchasing and inter-company, loyalty and stored value, integration and audit, reporting, F&B.
162 behavioural SQL checks pass (see `Plan.md` §13 for how they were run).

```
bootstrap/00_roles.sql                    cluster roles (run once, superuser)
migrations/00001-00007                    Phase 0-1: foundation, platform, org, IAM, finance/tax, catalog, pricing
migrations/00008_inventory_core.sql       ledger, balances, lots, serials, post_movement, location-scope RLS, partitions
migrations/00009_inventory_documents.sql  adjustments, transfers (in-transit), counts, reservations
migrations/00010_inventory_replenishment.sql  replenishment rules, FEFO, replenishment status, expiring lots
migrations/00011_crm_min.sql              customers, groups (+ deferred pricing FKs)
migrations/00012_sales_setup.sql          tenders, cash sessions and ledger, fiscal counters, X/Z readings
migrations/00013_sales_core.sql           sales, lines, discounts, taxes, payments (partitioned), returns, sync log
migrations/00014_sales_posting.sql        outbox, post_sale, void, returns, sync_batch, readings
migrations/00015_purchasing.sql           suppliers, POs, goods receipts, supplier returns, suggested orders
migrations/00016_intercompany.sql         inter-company invoice/receipt, franchise royalty basis
migrations/00017_crm_loyalty_stored_value.sql  loyalty points, gift cards, store credit
migrations/00018_integration.sql          webhooks, idempotency keys, external refs, tombstones, imports
migrations/00019_audit.sql                audit log + business events
migrations/00020_reporting_hardening.sql  reporting tables, partition maintenance, readiness / RLS / dictionary views
migrations/00021_fnb.sql                  F&B: floor, tabs, kitchen tickets, reservations
seed/01_demo_seed.sql                     HQ + franchisee demo tenant, plus a 2nd tenant for isolation tests
seed/02_operational_seed.sql              tenders, numbering, features, loyalty, F&B floor, opening stock
tests/verify_phase0_1.sql … verify_phase7.sql   per-phase suites, run as app_user, fully rolled back
scripts/run_local.sh                      apply up (and optionally down) without goose
scripts/partition_maintenance.sql         daily cron as app_owner
scripts/loadtest/*.sql                    pgbench scripts (post_sale, post_movement)
scripts/gen_data_dictionary.py            writes docs/DATA_DICTIONARY.md
docs/ERD.md                               Mermaid ERDs (Phases 0-1; later phases: see DATA_DICTIONARY.md)
```

## Running

```bash
psql -U postgres -f bootstrap/00_roles.sql
createdb -U postgres -O app_owner posmms
goose -dir migrations postgres "user=app_owner dbname=posmms sslmode=disable" up
psql -U postgres -d posmms -f seed/01_demo_seed.sql        # optional
psql -U postgres -d posmms -f seed/02_operational_seed.sql  # optional (needs 01)
for t in tests/verify_phase*.sql; do psql -U app_user -d posmms -f "$t"; done   # each => ALL TESTS PASSED
```

Requires **PostgreSQL 18+** for native `uuidv7()`. The extensions used (`ltree`, `citext`,
`btree_gist`, `pgcrypto`) are all trusted, so the database owner can create them. Run migrations
as `app_owner`; the API connects as `app_user`.

## Conventions (apply them to every new table)

| Rule | Why |
|---|---|
| `PRIMARY KEY (tenant_id, id)`, `id uuid DEFAULT uuidv7()` | Time-ordered inserts; offline terminals generate IDs; Citus-ready (distribution column in every key) |
| Composite FKs `(tenant_id, x_id) → (tenant_id, id)` | **FK checks bypass RLS.** A single-column FK would let tenant B reference tenant A's row (test T04 proves the composite FK blocks it) |
| Standard columns `created_at/by, updated_at/by, version`, plus `change_seq` on synced master data | Audit, optimistic locking, incremental sync |
| End each table with `SELECT app.register_table('schema.table');` | Grants, RLS policy, touch trigger, change_seq trigger, all applied the same way every time |
| `CHECK (... IN (...))` instead of `ENUM` types | Adding a value is a plain constraint swap |
| Money `numeric(19,4)`, qty `numeric(18,4)`, time `timestamptz` | No float; local-time `business_date` arrives with sales in phase 3 |
| Master data: `status` (`active/archived`). Hard-delete only for join rows | Partial-unique pain of `deleted_at` avoided; history kept |
| Prices, recipes, tax rates are **dated rows** with `EXCLUDE` overlap constraints | Change = close old row + insert new; history and audit for free |

## Tenant context from Go (GORM)

`SET LOCAL` can't take bind parameters. `set_config(name, value, true)` is the parameterised
equivalent and is also transaction-scoped, so it's safe with PgBouncer in transaction mode:

```go
type ReqCtx struct {
    TenantID, UserID string
    LocationScope    string // "*" or "{uuid,uuid}" from iam.accessible_location_ids()
}

func WithTenant(ctx context.Context, db *gorm.DB, rc ReqCtx, fn func(tx *gorm.DB) error) error {
    return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
        if err := tx.Exec(`SELECT set_config('app.tenant_id', ?, true),
                                  set_config('app.user_id', ?, true),
                                  set_config('app.location_ids', ?, true)`,
            rc.TenantID, rc.UserID, rc.LocationScope).Error; err != nil {
            return err
        }
        return fn(tx)
    })
}
```

Every query must go through this wrapper. If it doesn't, RLS returns zero rows (fail closed, T01),
so the bug shows up as an empty result instead of a data leak.

GORM model notes:

```go
type Product struct {
    TenantID  uuid.UUID `gorm:"type:uuid;primaryKey"`
    ID        uuid.UUID `gorm:"type:uuid;primaryKey;default:uuidv7()"`
    Code      string
    Version   int
    ChangeSeq int64     `gorm:"->"` // read-only: trigger-maintained
}
func (Product) TableName() string { return "catalog.products" }
```

- Mark trigger- or generated columns read-only (`gorm:"->"`): `path`, `depth`, `change_seq`, and `legal_entity_id` on locations.
- Optimistic locking: `UPDATE ... WHERE tenant_id=? AND id=? AND version=?`. Zero rows affected means a conflict, so return 409. The trigger increments `version`.
- Policy violations raise SQLSTATE `42501`. Map it to HTTP 403.

## Key mechanisms

**Org hierarchy (`org.org_units`, ltree).** A tree of any depth per tenant: root → brand / region /
area / group → legal_entity → location. Legal entities and locations are tree nodes themselves.
`org.locations.legal_entity_id` is *derived* from the nearest legal-entity ancestor. Moving a node
re-paths its whole subtree in one statement (T09). Cycles are rejected and locations are always leaves.

**Ownership + policies.** Products, categories, brands, modifier groups, price lists and promotions
have an `owner_org_unit_id`.
- They are visible to the owner's subtree, so HQ items flow down and a franchisee's local items stay local (T23).
- `org.org_policies` on a node govern its **descendants**. They combine **strictest-wins**: a franchisee can tighten what HQ set but never loosen it (T20).
- `org.tg_enforce_policy` blocks forbidden local creation (T22) and overrides of locked fields (T25) at write time.

**Price resolution (`pricing.resolve_price`).** Candidate lists are the assignments on the
location's ancestor-or-self nodes, filtered by channel, customer group, currency, validity and
quantity tier. Ranking: customer-group specific first, then nearest node, then priority, then
highest tier. If an ancestor locked `pricing.price`, assignments below the lock are ignored, so a
franchisee can't undercut a locked HQ price (T18), and new ones are rejected (T19).

**Assortments.** Per-node, field-by-field overrides (ranged / sellable / purchasable / display name),
where the nearest non-NULL value wins (`catalog.effective_variant`).

**Item model.**
- `product_type` says what the item is commercially; `inventory_mode` says how a sale moves stock: `stocked`, `components` (kits), `recipe` (made-to-order F&B) or `none`.
- `tracking_mode` is `none`, `lot` or `serial`, and lot/serial tracking requires `stocked`.
- The variant is the SKU that every other domain references.

**Tax as data.**
- Rates are dated rows keyed by jurisdiction × tax category; parent jurisdictions are walked automatically.
- Country rules live in `tax.fiscal_profiles.rules` (PH BIR: accumulated grand total, X/Z readings, permit numbers).
- SC/PWD discounts are `pricing.discount_types` rows with `base = price_excl_tax`, `tax_effect = vat_exempt` and `capture_fields` for the ID number, not code.

**Document numbering.** `org.next_document_number()` is gapless: a row lock in the caller's
transaction serialises issuance. `org.reserve_sequence_block()` hands an offline terminal a
contiguous range, and an `EXCLUDE` constraint guarantees blocks never overlap (T29–T31).

**Sync.** Master tables carry `change_seq` from one global sequence. Terminals pull
`WHERE tenant_id=? AND change_seq > :cursor ORDER BY change_seq`. Sequences aren't transactional, so
a row can commit with a lower value after the cursor has passed it. Clients therefore **re-pull with
an overlap** (e.g. cursor − 1000, or the last 60 s) and upsert idempotently. Phase 5 adds
`integration.sync_tombstones` for the few hard-deleted join rows.

## Known trade-offs

- `ltree` labels are the UUID without hyphens (32 chars), so a 10-level path is ~330 bytes. That's fine at this size; codes would be shorter but can change.
- The org-scope RLS (`app.location_ids`) is defined now but only applied to transactional, location-bound tables (sales, stock) in phases 2–3. Master data stays tenant-RLS plus app-level scope checks, as planned.
- `iam.users` is global and has no RLS. The API role has column-level SELECT only (no password hashes, T05); credentials are handled by `app_platform`.

## Performance (laptop, PG 17, 16 clients)

- `inventory.post_movement` on one contended balance row: about 1,000 tps, with 0 lost updates (ledger = balance).
- `sales.post_sale`, a full sale with stock, cash, fiscal, outbox and hooks: about 21 ms with one client.
  Sales on a single terminal serialise on its fiscal counter and receipt sequence (about 35 tps), which is
  by design. Throughput scales with the number of terminals.
