# API architecture and coding conventions

This is the Go side of the POS + MMS SaaS. The database design lives in
[`pos-mms-schema/Plan.md`](../pos-mms-schema/Plan.md). This document covers how the API is laid out,
the rules that keep it maintainable as modules are added, and how to add the next module.

## 1. Layout

```
main.go                      TEMPLATE: env loading, config.PostgreSQLConnect(), CORS/logger/recover, TLS/listen
routers/app_route.go         TEMPLATE: route registry; its last line calls posmms.MustMount(apiV1)
pkg/                         TEMPLATE: config (DB connect), global (responses), services (encryption),
                             middleware/* libraries (encryption, hashing, logger, utility)
internal/
  app/                       MustMount: builds module deps on the template's DB pools, registers modules
  config/                    typed Config, loaded once from env
  database/                  pools, Tx/ReadTx (RLS context), Postgres error -> HTTP mapping
  middleware/                cross-cutting only: request context, authn, permission/module gates, access log
  shared/                    framework-level helpers, no business rules
    apperror/                the one error type (status + stable code + safe message)
    response/                the one JSON envelope
    reqctx/                  who/tenant/scope, carried in context.Context
    authz/                   node-level permission + location-scope checks
    httpx/ validator/        bind + validate requests
    pagination/ pgtype/      paging; jsonb and text[] column types
    security/ cache/         passwords, JWT, API keys; TTL cache
  modules/
    module.go router.go      Module interface, Deps, Routers
    <module>/
      module.go              wiring: repo -> service -> controller
      route.go               URL table + per-route middleware
      controller/            HTTP only
      service/               business rules, transactions, authorization
      repository/            runs SQL on the tx it is given
      script/                SQL text, one const per statement
      model/                 entities (rows) + DTOs (requests/responses)
pos-mms-schema/              migrations, seed, SQL tests (the database is the source of truth)
```

Modules, by plan phase:

| Phase | Modules |
|---|---|
| 0–1 | `auth`, `platform`, `org`, `iam`, `catalog`, `pricing` |
| 2 | `inventory` |
| 3 | `crm`, `sales` |
| 4 | `purchasing`, `loyalty`, `storedvalue` |
| 5 | `integration`, `audit` |
| 6 | `reporting` |
| 7 | `fnb` |
| 8 | `platformadmin` (platform console, `/platform/*`), `devices` (POS pairing and on-device sign-in) |
| dev only | `utility` (`hash-password`) |

`cmd/worker` is the background binary: outbox relay, webhook sender, and hourly housekeeping (reservation and
point expiry, idempotency purge, report refresh). It starts up like the template's `main.go` and uses the
`PLATFORM` pool. `cmd/platform-admin` creates the first platform super admin on a server
(`-email`, `-role`; password from `PLATFORM_ADMIN_PASSWORD` or generated and printed once).

**Template boundary.** The template files stay as they are. The modules plug in at a single point: the
`posmms.MustMount(apiV1)` line in `routers/app_route.go`. `internal/database` doesn't open connections of
its own. It names the pools that `config.PostgreSQLConnect()` placed in `config.DBConnList` by their
`DB_<n>_NAME_<KEY>` (same order the template appends them) and picks `APP` (app_user) and `PLATFORM`
(app_platform). Template routes (`/`, `/api/v1/`, `/api/v1/utility/encrypt-data|decrypt-data`) keep the
template's response helpers; module routes use `internal/shared/response`.

## 2. Request lifecycle

```
template (main.go): cors -> logger -> recover
modules (/api/v1, registered by MustMount): renderErrors -> requestid -> RequestContext(timeout) -> limiter
  -> [route] Authenticate -> RequireTenant -> RequirePermission/RequireModule
  -> controller -> service -> db.Tx(ctx) { set_config(tenant, user, location_ids) ; repository SQL }
  -> response envelope   |   error -> renderErrors -> apperror -> envelope
```

`renderErrors` does the job of `fiber.Config.ErrorHandler` for module routes, so the template's `fiber.New`
call stays unchanged. Because the template registers its own routes before `MustMount`, the module
middleware never runs on them.

- **Authenticate** accepts `Authorization: Bearer <jwt>` (users) or `X-API-Key: <prefix>.<secret>` (integrations).
  An access token carries `tid` (tenant) and `mid` (membership). Each request resolves the membership into
  permissions, enabled modules and the location scope (`iam.accessible_location_ids`), cached for
  `MEMBERSHIP_CACHE_TTL`.
- **Token types:** `user` (after login, before choosing a tenant), `access` (tenant-bound), and `refresh`
  (accepted only by `POST /auth/refresh`).
- **Route groups** (`modules.Routers`): `Public`, `User` (token, no tenant needed) and `Tenant`. They share
  the `/api/v1` prefix. Middleware is attached per route (see `modules/router.go`), because Fiber's group
  middleware is a prefix-wide `Use` that would also hit public routes.

## 3. Layer rules

| Layer | Does | Never does |
|---|---|---|
| controller | bind and validate (`httpx.BindJSON/BindQuery`), read params, call one service method, write `response.*` | SQL, transactions, permission logic, building error JSON |
| service | business rules, opening the transaction (`db.Tx` / `db.ReadTx`), `authz.RequireAt` / `RequireLocation`, composing repositories | reading HTTP headers, `fiber.Ctx` |
| repository | run `script.*` SQL on the `*gorm.DB` it is given and map 0 rows to `NotFound` / `VersionConflict` | open transactions, decide permissions |
| script | SQL text only | logic |
| model | structs; validation tags on DTOs | behaviour |

**Thin controllers.** When a handler would only "bind → call one service method → respond", use the generic
adapters in `internal/shared/httpx/handlers.go`:

| Adapter | Use for |
|---|---|
| `httpx.Body` | JSON body |
| `httpx.ID` | path ID |
| `httpx.IDBody` | path ID and JSON body |
| `httpx.Query` | query parameters |
| `httpx.Page` | query filter plus `?page=&limit=` |
| `httpx.Get` | no input |

Modules from Phase 2 on bind these in `route.go` (or in a one-file `controller/`). Write a hand-written
controller only when a handler has HTTP-specific logic, such as a multipart upload (`integration/route.go`).

**Transaction helpers.** `database.Read`, `database.Write` and `database.Paged` wrap `db.ReadTx` / `db.Tx`
for services that return a value.

**Dependency direction:** `controller → service → repository → script`. Every layer may use `model` and
`shared/*`. Nothing imports `internal/app`.

**Cross-module rule:** a module uses another module only through an interface that the **consumer**
declares, and it may import the other module's `model` package (its data contract). It must never import
another module's `repository` or `script`. Example: `pricing/service.VariantFinder` is satisfied by
`catalog/service.Service.ScanTx`, and `app/routes.go` passes one into the other.

**Transaction-aware service methods** (`...Tx(tx, ...)`) let a caller run another module's logic inside its
own transaction. Use them for anything that must commit or roll back together, such as gapless document
numbers: `org.Service.NextDocumentNumberTx`. That is why there is no HTTP route that issues a number by
itself.

## 4. Multi-tenancy and security rules (non-negotiable)

1. **Every tenant query goes through `db.Tx` / `db.ReadTx`.** They call
   `set_config('app.tenant_id' | 'app.user_id' | 'app.location_ids', ?, true)`, which is transaction-scoped
   and safe behind PgBouncer. Without them RLS returns zero rows, so the failure is closed and visible as
   empty results, not as a data leak.
2. **The `PLATFORM` pool (`app_platform`, BYPASSRLS) is for the auth module only**: login, the membership
   list and API-key lookup. Every query on it filters `tenant_id` explicitly. Mark these statements
   `[PLATFORM]` in `script/`.
3. **Two-level authorization.** Routes check that the caller holds a permission anywhere
   (`middleware.RequirePermission`). Services check it at the specific org node
   (`authz.RequireAt(ctx, tx, "catalog.manage", ownerOrgUnitID)`), because roles are granted on subtrees.
4. **Location scope.** Master-data queries filter with
   `app.location_scope_is_all() OR id = ANY(app.current_location_ids())`, and services call
   `authz.RequireLocation` before location-bound work. From Phase 2, transactional tables also enforce it in
   RLS (`app.enable_location_scope`).
5. **No privilege escalation.** IAM only lets a user grant roles or permissions they hold themselves at that
   node.
6. **Let the database enforce its own rules.** Policy triggers (42501), CHECK, EXCLUDE and RAISE are mapped
   by `database.MapError` to 403/409/422 with stable codes. Don't duplicate those rules in Go. Only add Go
   defaults or validation where they give a friendlier message.
7. The module's dev helper (`/utility/hash-password`) is mounted only when `ENABLE_UTILITY_ROUTES=true`, and
   startup fails if that is set in production. The template's own `/utility/decrypt-data` is always mounted
   by `routers/app_route.go`. Gate or remove it before production, because it reveals secrets.

## 5. Conventions

- **Errors:** return `apperror.*` or the raw error from a service. Never write an error response by hand.
  `Code` values are a client contract: add new ones, never rename.
- **Envelope:** `{response_time, request_id, ret_code, message, response, meta, error{code, fields}}`. It
  keeps the template's field names.
- **Partial updates:** pointer fields in the DTO plus `SET col = COALESCE(?, col)`. Omitted means unchanged.
  Clearing a nullable field needs an explicit endpoint or flag.
- **Optimistic locking:** every update DTO carries `version`. Use `database.UpdateVersioned`, which returns
  409 `VERSION_CONFLICT` for a stale version and 404 for a missing row. The touch trigger bumps `version`.
- **Dated master data** (prices, tax rates, recipes): close the open row and insert a new one, never update in
  place (`pricing.Service.SetPrice`).
- **Money and quantities:** `decimal.Decimal`. JSON carries them as strings, so precision is never lost.
- **Read-only columns** (`path`, `depth`, `legal_entity_id`, `change_seq`, `version`) are selected but never
  written.
- **Paging:** `?page=&limit=` (max 200) with `meta.has_more`, without COUNT(*). Terminal sync uses
  `change_seq` cursors (`GET /catalog/changes/:entity?since=`), and clients re-pull with an overlap.
- **Files:** `<module>_controller.go`, `<module>_service.go`, `<module>_repository.go`, `<module>_script.go`,
  `<module>_model.go` and `<module>_dto.go`. Split a layer into more files by aggregate once it passes about
  400 lines (e.g. `product_service.go` and `variant_service.go`).
- **API versioning:** at the router (`/api/v1`). Add a `v2` controller only for the endpoints that actually
  change, and keep services shared.

## 6. Adding a module (example: Phase 2 `inventory`)

1. Write the migration first (`pos-mms-schema/migrations/00008_inventory_core.sql`), with its SQL tests.
2. `mkdir internal/modules/inventory/{controller,service,repository,script,model}`.
3. `script/inventory_script.go`: e.g. `PostMovement = "SELECT * FROM inventory.post_movement(?, ...)"`.
   Business invariants stay in the database function.
4. `model/`: `StockBalance`, `StockMovement`, and DTOs such as `PostAdjustmentRequest` with `validate` tags.
5. `repository/`: one method per statement, each taking `tx *gorm.DB`.
6. `service/`: declare the `Repository` interface, plus interfaces for anything you need from other modules
   (e.g. `VariantFinder`). Open `db.Tx`, call `authz.RequireLocation`, and call the repository.
7. `controller/` + `route.go`: gate with `RequirePermission("inventory.adjust")` and, for lot routes,
   `RequireModule("lot_tracking")`.
8. `module.go`: `New(deps, ...)`. Then add one line to the module list in `internal/app/routes.go`.
9. Tests: unit-test the service with a fake repository; add an integration test against Postgres 18
   (see §8).

Every planned module now exists. In practice, multi-step business transactions were built as single database
functions rather than as Go services calling each other's `...Tx` methods:

- `sales.post_sale` does numbering, pricing and tax, stock, cash, fiscal counters, the outbox and the hooks.
- `fnb.close_order` calls `sales.post_sale`.
- `purchasing.post_goods_receipt` posts stock through the inventory functions.

So the Go layer stays thin, and the invariants are enforced however the database is reached.

## 7. Endpoints (v1)

| Area | Routes |
|---|---|
| health | template: `GET /`, `GET /api/v1/`; modules: `GET /api/v1/health/ready` (pings the DB pools) |
| auth | `POST /auth/login`, `POST /auth/refresh`, `GET /auth/me`, `GET /auth/tenants`, `POST /auth/switch-tenant` |
| tenant | `GET /tenant`, `GET /tenant/features`, `GET\|PUT\|DELETE /tenant/settings/:key` |
| org | `/org/units` (list, get, create, patch, `/:id/move`), `/org/legal-entities`, `/org/locations` (+ `/:id/terminals`), `PATCH /org/terminals/:id`, `/org/terminals/:id/sequence-blocks`, `/org/document-sequences` (+ `/:id/blocks`) |
| iam | `/iam/permissions`, `/iam/roles` (+ `/:id/permissions`), `/iam/memberships` (`POST` adds staff, creating the user when new; + `/:id/roles`, `DELETE /:id/roles/:assignmentId`, `PUT\|DELETE /:id/pin`) |
| devices | tenant: `POST /org/terminals/:id/pairing-code`, `GET /org/terminals/:id/devices`, `POST /org/devices/:id/revoke`; device (`X-Device-Key`): `POST /devices/pair` (public), `GET /devices/me`, `POST /devices/login` (email + password or employee code + PIN), `GET /devices/roster` (offline PIN sign-in), `POST /devices/sync` (offline sales, cashier per sale) |
| platform console | platform token only: `POST /platform/auth/login\|refresh`, `GET /platform/auth/me`, `/platform/overview`, `/platform/tenants` (list, get, `POST` provision, `PATCH`, `PUT /:id/features`, `PUT /:id/subscription`, `POST /:id/support-sessions`, `GET /:id/terminals`, `POST /:id/terminals/:terminalId/pairing-code`, `POST /:id/devices/:deviceId/revoke`), `/platform/support-sessions` (+ `/:id/end`), `/platform/plans` (+ `PATCH /:id`), `/platform/admins` (super_admin), `/platform/audit`; subscription control: `GET /platform/subscriptions`, `GET /platform/tenants/:id/subscription`, `POST /:id/subscription/{extend,cancel,reactivate}`, `PUT /:id/subscription/limits`, `GET\|POST /:id/payments`, `GET /:id/usage`, `GET /platform/settings/catalog`, `GET /:id/settings`, `PUT\|DELETE /:id/settings/:key` |
| catalog | `/catalog/products` (+ `/:id/variants`), `/catalog/uoms`, `/catalog/categories`, `/catalog/tax-categories`, site products: `GET /catalog/locations/:id/products`, `GET\|PUT /catalog/assortments`, `DELETE /catalog/assortments/:id` (reset to inherit), `GET /catalog/changes/availability?location_id=&since=`, `GET /catalog/scan/:barcode?location_id=`, `GET /catalog/changes/{products\|variants\|barcodes}?since=` |
| pricing | `/pricing/price-lists` (+ `/:id/assignments`, `/:id/items`), `GET /pricing/resolve`, `POST /pricing/quote` |
| pricing (more) | `GET /pricing/discount-types`, `GET /pricing/promotions` |
| inventory | `/inventory/balances`, `/movements`, `/reason-codes`, `/lots` (+ `/:id/status`), `/serials`, `/expiring-lots`, `/adjustments` (+ `/:id/post`, `/:id/reverse`), `/transfers` (+ `/:id/ship`, `/receive`, `/cancel`), `/counts` (+ `/:id/start`, `PUT /:id/entries`, `/submit`, `/post`, `/cancel`), `/reservations` (+ `/:id/release`), `PUT /replenishment-rules`, `/replenishment-status` |
| crm | `/crm/customer-groups`, `/crm/customers` (+ `PATCH /:id`, `/:id/anonymize`) |
| sales | `/sales/tender-types`, `PUT /sales/location-tenders`, `/sales/locations/:id/tenders`, `/sales/cash-sessions` (+ `/:id/operations`, `/close`, `/x-reading`), `POST /sales/sales`, `GET /sales/sales[/:id]`, `/sales/sales/:id/void`, `/sales/returns[/:id]`, `POST /sales/sync`, `/sales/terminals/:id/fiscal-counters`, `/sales/terminals/:id/z-reading`, `/sales/readings` |
| purchasing | `/purchasing/suppliers`, `/supplier-items`, `/purchase-orders` (+ `/:id/{submit,approve,send,cancel,close}`), `/suggested-orders`, `/goods-receipts` (+ `/:id/post`), `/supplier-returns` (+ `/:id/post`), `/intercompany-documents`, `/franchise-sales-basis` |
| loyalty | `/loyalty/programs`, `/loyalty/accounts` (+ `/:id/adjust`), `POST /loyalty/expire` |
| stored value | `/stored-value/accounts` (+ `/:id/load`, `/adjust`, `PATCH /:id/status`) |
| integration | `/integration/webhooks` (+ `/:id/rotate-secret`, `/:id/deliveries`), `/integration/external-refs`, `/integration/imports` (multipart CSV) |
| audit | `/audit/logs`, `/audit/business-events` |
| reports | `/reports/daily-sales?group_by=`, `/daily-tenders`, `/stock-snapshot`, `POST /reports/refresh` |
| fnb | `/fnb/areas`, `/tables` (+ `/:id/status`), `/stations`, `/orders` (+ `/:id/items`, `/fire`, `/cancel`, `/close`), `/items/:id/void`, `/kitchen-tickets` (+ `/:id/status`), `/reservations` (+ `/:id/status`, `/:id/seat`) |
| utility | template: `POST /utility/encrypt-data`, `/decrypt-data`; module (dev): `POST /utility/hash-password` |

Any mutating tenant route accepts an `Idempotency-Key` header. A repeat of the same request replays the first
response (`Idempotent-Replayed: true`). The same key with a different body returns 422. The `X-Terminal-ID`
header is recorded in the audit log.

## 8. Running locally

1. Database (Postgres 18+): follow `pos-mms-schema/Plan.md` §12.
2. Encrypt the credentials with the template route `POST /api/v1/utility/encrypt-data` (template readme).
3. In `envs/.env-<environment>`, keep the template's variables and add the module's (see
   [`.env.example`](../.env.example)): `JWT_SECRET`, plus **two** targets on the same database:
   `DB_1_NAME_APP` on a host entry that connects as `app_user`, and `DB_2_NAME_PLATFORM` on one that
   connects as `app_platform`.
4. Seeds: `seed/01` + `seed/02` (demo tenant), `seed/03` (console admins `admin@platform.test` and
   `support@platform.test`, the `starter` plan). The seed's password hashes are placeholders. Get a real one from `POST /api/v1/utility/hash-password`, then
   `UPDATE iam.users SET password_hash = '<hash>' WHERE email = 'owner@demo.test';` as `app_platform`.
5. `go run .`, then `GET /api/v1/health/ready`, then `POST /api/v1/auth/login`.

## 9. Platform console and POS devices

- **Tokens.** `typ=platform` tokens are accepted only on `/platform/*` (`middleware.AuthenticatePlatform`) and
  rejected by `middleware.Authenticate`; tenant tokens are rejected on `/platform/*`. The admin's role is
  re-checked on every request (cached `MEMBERSHIP_CACHE_TTL`). Roles: `super_admin` (all), `support` (read,
  provision, support sessions, devices), `billing` (read, plans, subscriptions, tenant status).
- **Support sessions.** `POST /platform/tenants/:id/support-sessions {reason, minutes}` returns a normal tenant
  access token (claim `ssn`, no refresh) for a flagged membership with an all-permission role that expires with
  the session. The Back Office works unchanged with it; `GET /auth/me` returns `support_session_id` so the UI can
  show a banner. Ending the session suspends the membership immediately. Tenant audit rows carry the admin's
  user id; console actions go to `platform.admin_audit`.
- **Device pairing.** A pairing code (8 characters, 15 minutes, single use) binds a device to a terminal and
  returns a device key once; pairing again replaces the previous device. Devices send `X-Device-Key` to
  `/devices/me` (boot context + heartbeat) and `/devices/login`; the cashier's token is a normal tenant pair
  and must be allowed at the terminal's location.

- **Subscriptions (00024).** Plan limits are enforced by triggers: stores (`max_locations`), terminals
  (`max_terminals`) and modules (plan + add-ons); `max_staff` is reported only. A tenant without a live
  subscription is not limited. `cmd/worker` runs `platform.run_subscription_lifecycle()` hourly (trial/period
  end -> past_due -> expired after grace -> tenant suspended for billing; scheduled cancellations). Billing is
  manual: `platform.record_subscription_payment` extends the period and lifts billing suspensions.

## 10. Testing

- `go test ./...` covers JWT, passwords, API keys, the `text[]` codec, Postgres error mapping, validation
  paths, location scope, the full middleware chain with a fake resolver, and mounting every module's routes.
- Database behaviour (RLS, policies, pricing) is covered by `pos-mms-schema/tests/*.sql`.
- `scripts/smoke_test.py` is the end-to-end API test. Run it against a disposable database with both seeds and
  the seed users' password set: `python scripts/smoke_test.py http://localhost:8000 [password]`. It covers
  every module through HTTP (134 checks). Add `--webhook <receiver-url> <secret-file>` to also register a
  webhook for the worker to deliver.
- **Next step:** run the smoke test in CI against `postgres:18` (apply migrations, then both seeds).
