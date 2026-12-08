# Frontend Build Guide: POS / MMS

This guide describes the UI/UX and frontend architecture for the POS/MMS SaaS. It is based on the backend as built: the Go API in `internal/modules`, PostgreSQL with row-level security, and Plan.md Phases 0–7.

- **For:** frontend engineers and UI/UX designers.
- **API:** every path below is relative to `{{baseUrl}}/api/v1`.
- **Examples:** working request/response examples for every endpoint are in `docs/postman/`.

---

## 1. What we are building

The product is four client apps on one API, plus one optional display:

| App | Users | Device | Key constraint |
|---|---|---|---|
| **Platform Console** (web, Next.js; §11) | Your own staff: super admins, support, billing | Desktop browser, separate domain | Cross-tenant; every action audited; never shares a session with tenant apps |
| **Back Office** (web, Next.js) | Owners, managers, buyers, inventory staff, admins | Desktop / laptop browser | Dense data, many modules, permission-driven navigation |
| **POS Terminal** (**Electron desktop app**, Next.js UI) | Cashiers, servers, supervisors | Windows touch all-in-one / desktop, barcode scanner, receipt printer, cash drawer | **Must keep selling offline**; speed is the main UX goal |
| **Kitchen Display (KDS)** (Electron, or browser) | Kitchen / bar staff | Wall-mounted screen or tablet | Glanceable and touch-only; refreshes itself |
| Customer display *(optional)* | Shoppers | Second screen on POS | Mirrors the basket and totals; read-only |

All apps share one API client, one auth/session layer, one design system and one permission model. Build them as a **monorepo**:

```
apps/
  console/           # Next.js web app for platform admins (own domain, e.g. admin.yourapp.com)
  backoffice/        # Next.js web app (deployed normally)
  pos/               # Next.js UI, built as a static export for the desktop shell
  pos-desktop/       # Electron shell: main process, preload, hardware, local DB, auto-update
  kds/               # Next.js UI (static export); runs in Electron or a browser
packages/
  api-client/        # typed client, envelope + error handling, idempotency, auth refresh
  auth/              # session store, tenant switching, permission/module guards
  ui/                # design system (tokens, components)
  domain/            # money/decimal helpers, UUIDv7, formatters, enums
  offline/           # OfflineStore interface, outbox, sync engine (POS only)
```

Use pnpm workspaces with Turborepo, so every app shares the same `packages/*`.

**Stack.** The rules below assume these choices.

- **Framework:** Next.js (App Router) with React and TypeScript.
  - **Back Office:** a normal Next.js deployment. Server components and route handlers are allowed, but the Go API stays the only backend; Next.js does not hold business logic.
  - **POS and KDS:** static export (`output: 'export'`), loaded by Electron (§1.1). No server features are available there.
- **Desktop shell (POS):** Electron, see §1.1.
- **Server state:** TanStack Query (caching, retry, optimistic updates).
- **Client state:** Zustand, for the session, the POS basket and settings.
- **Routing:** Next.js App Router. In the static POS/KDS builds, put record IDs in query params or client state (e.g. `/sale?id=…`), not in dynamic segments such as `/sale/[id]`. A static export cannot pre-render unknown IDs.
- **Forms and validation:** React Hook Form with Zod. The Zod schemas mirror the backend `validate:` tags.
- **Back Office tables:** TanStack Table.
- **POS offline storage:** SQLite (`better-sqlite3`) in the Electron main process, behind the `OfflineStore` interface (§9.3). A Dexie (IndexedDB) implementation remains available for a browser build.
- **Money:** `decimal.js` or `big.js`. **Never use JS `number` for money or quantity.**
- **i18n:** `next-intl` or equivalent. `iam.users.locale` exists, and the default is PH English.

### 1.1 Platform decision: POS as a desktop executable

**Decision:** the POS ships as an **Electron** desktop app (Windows `.exe` installer first). It renders the Next.js POS UI from a static export.

**Why Electron.** Tauri was the main alternative; the comparison:

| | **Electron** (chosen) | Tauri | Browser PWA |
|---|---|---|---|
| Rendering engine | Bundled Chromium: same engine on every till | System WebView2 (Windows): varies with OS updates | Whatever browser is installed |
| Receipt printer / cash drawer / scale | Mature Node libraries (`node-thermal-printer`, `serialport`, `usb`), raw TCP 9100 | Needs Rust plugins or custom code | WebUSB/Web Serial only; patchy, prompts the user |
| Local database | `better-sqlite3` in the main process | SQLite plugin (Rust) | IndexedDB only (browser may evict it) |
| Auto-update | `electron-updater` (proven, staged rollouts) | Built-in updater (fine) | Service worker refresh |
| Kiosk, auto-start, single instance | Built in | Built in | Not really |
| Installer size / RAM | ~90–150 MB / higher | ~5–15 MB / lower | none |
| Team skills | JavaScript/TypeScript only | Needs some Rust for hardware | JS only |

The extra size and memory don't matter on a dedicated till. Bundled Chromium and Node hardware libraries remove the riskiest parts of a POS. **Consider Tauri** only if the POS must run on very low-spec hardware, or if installer size becomes a real problem.

**How the pieces fit:**

```
┌──────────────── Electron app (pos-desktop) ─────────────────┐
│ Main process (Node)                                         │
│   • SQLite: catalog cache, outbox, receipt block, held      │
│     baskets, sync cursors                                   │
│   • Sync engine (runs even if the window reloads)           │
│   • Printer / cash drawer / scale / customer display        │
│   • safeStorage: device token, encrypted with Windows DPAPI │
│   • electron-updater, single-instance lock, kiosk window    │
│        ▲  IPC (typed, narrow)                               │
│ Preload: contextBridge → window.pos.{db, print, drawer,     │
│          scale, device, update}                             │
│        ▼                                                    │
│ Renderer: Next.js static export, served from app://pos/     │
│   • UI only; calls the Go API over HTTPS + window.pos.*     │
└─────────────────────────────────────────────────────────────┘
                 │ HTTPS (Bearer, X-Terminal-ID)
                 ▼
          Go API  /api/v1  (unchanged)
```

**Build rules:**

1. **Static export.** Set `output: 'export'` and `images: { unoptimized: true }` in `next.config` for `apps/pos` and `apps/kds`.
   - Middleware, route handlers, server actions and SSR are not available there. Write POS pages as client components.
   - Serve the export through a custom `app://` protocol registered with `protocol.handle`, not through `file://`. Routing, relative paths and CSP all behave correctly this way.
2. **Development.** Run `next dev` and point Electron's window at `http://localhost:3000`. Production loads `app://pos/index.html`.
3. **Packaging.** Package with `electron-builder`: an NSIS installer for Windows, code-signed (an EV certificate avoids SmartScreen warnings), with auto-update from a private release feed.
4. **Hardware access lives only in the main process.** The UI calls `window.pos.print(receipt)`, `window.pos.drawer.open()`, `window.pos.scale.read()` and so on. Keep a browser fallback (no-op or dialog) so the same UI runs in plain `next dev` without Electron.
5. **Offline data lives in the main process.** SQLite through `window.pos.db.*`, implementing the `OfflineStore` interface. The outbox therefore survives renderer crashes and reloads, and is never cleared with the browser cache.

**Security baseline (required):**

- `contextIsolation: true`, `nodeIntegration: false`, `sandbox: true`.
- Expose a **narrow, typed** preload API. Never expose `ipcRenderer` or Node modules directly.
- Validate every IPC payload in the main process.
- Set a strict CSP: scripts only from `app://`, `connect-src` only to the API origin.
- Block navigation and `window.open` to any other origin.
- Store the device/refresh token with `safeStorage` (DPAPI on Windows), not in `localStorage`.
- Updates are signed, and the app verifies the signature before installing.

**Till behaviour:**

- Single-instance lock. An optional **kiosk / full-screen mode**, with a supervisor exit.
- Auto-start with Windows.
- Second-monitor detection for the customer display.
- A crash reporter that includes the `terminal_id`.

**Back Office stays a website.** It needs no desktop build; managers use it in a normal browser. The KDS can run in Electron (recommended for wall screens: kiosk mode, auto-start) or in a browser tab.

---

## 2. API contract the frontend must honour

### 2.1 Response envelope

Every response, success or error, uses the same envelope:

```json
{
  "response_time": "2026-11-27T12:44:01.79Z",
  "request_id": "Sir7YYG7pJx_82...",
  "ret_code": "200",
  "message": "success",
  "response": { },
  "meta": { "page": 1, "limit": 50, "has_more": true },
  "error": { "code": "VALIDATION_FAILED", "fields": [{ "field": "lines[0].qty", "rule": "dgt0", "message": "..." }] }
}
```

- The payload is always `response`, and `meta` carries pagination.
- The API client should unwrap `response` and throw a typed `ApiError { status, code, message, fields, requestId }`.
- **Show `request_id`** in error toasts and in the "Report a problem" dialog. It matches the server access log.

### 2.2 Error codes → UX

| `error.code` | HTTP | UX treatment |
|---|---|---|
| `VALIDATION_FAILED` | 400/422 | Map `fields[]` to inline form errors; focus the first invalid field |
| `BAD_REQUEST` | 400 | Toast with message |
| `UNAUTHENTICATED` | 401 | Try one silent refresh; if that fails, go to login and keep the route to return to it |
| `FORBIDDEN` | 403 | "You don't have access" panel. On POS, offer **Supervisor override** (§6.6) |
| `FEATURE_DISABLED` | 403 | Hide the feature. If it is still reached, show an "Upgrade / enable module" empty state |
| `TENANT_INACTIVE` | 403 | Full-screen block: "Account suspended, contact your administrator" |
| `NOT_FOUND` | 404 | Not-found page / "record was removed" |
| `VERSION_CONFLICT` | 409 | "Someone else changed this record." Offer **Reload** and **Compare** (§2.4) |
| `DUPLICATE` / `CONFLICT` | 409 | Inline error on the unique field (code, SKU, barcode, email) |
| `BUSINESS_RULE` / `POLICY_VIOLATION` | 422 | Show the server message as written; these are written for end users (e.g. "payment short", "document already posted", "price below floor") |
| `RATE_LIMITED` | 429 | Back off and retry; show a subtle "slow down" message |
| `TIMEOUT` / `SERVICE_UNAVAILABLE` / `INTERNAL` / network | 5xx | Retry with backoff for idempotent calls. **On POS, switch to offline mode (§6)** |

### 2.3 Headers the client sends

| Header | When |
|---|---|
| `Authorization: Bearer <access token>` | Every authenticated call |
| `Idempotency-Key: <uuid>` | **Every create/post action**: create forms, post document, payments, imports. Generate the key when the user opens the action and reuse it on retries. A replay returns the original result with `Idempotent-Replayed: true` |
| `X-Terminal-ID: <terminal uuid>` | Every POS / KDS call. The server attributes audit entries to it |
| `Content-Type: application/json` | JSON bodies; CSV imports use `multipart/form-data` |

### 2.4 Optimistic locking

- Editable master records return a `version` field. Examples: org units, locations, terminals, products, customers, webhooks, reservations.
- `PATCH` must send back the `version` that was loaded. If the record changed in the meantime, the API answers `409 VERSION_CONFLICT`.
- Forms keep the loaded `version` in hidden state.
- On a conflict, refetch, show a diff of the changed fields, and let the user re-apply their edits. **Never auto-retry a PATCH with a bumped version.** That would silently overwrite someone else's change.

### 2.5 Pagination, filters, money

- **Pagination:**
  - List endpoints take `?page=&limit=`; the default limit is 50 and the maximum is 200.
  - `meta.has_more` drives infinite scroll or "Next". There is **no total count**, so do not design "page 3 of 47".
- **Filters:** filters are query params such as `q`, `status`, `location_id`, `from`, `to`. Keep them in the URL so views can be bookmarked and shared.
- **Money and quantity:**
  - Money and quantities arrive as **decimal strings** (`"35.00"`, `"0.250"`). Send them back as strings too.
  - Format with the tenant currency (PHP by default; `multi_currency` adds others).
  - Weighed items show 3 decimals.
- **Dates:**
  - Timestamps are UTC ISO-8601; render them in the **location's timezone**, not the browser's.
  - `business_date` is a plain date tied to the store's trading day. Show it as is.
- **IDs:** IDs are UUIDv7. The POS generates IDs client-side for offline documents (`id`, `client_txn_id`).

---

## 3. Authentication, tenants and sessions

### 3.1 Token model

The API issues three token types:

| Token | Lifetime | Used for |
|---|---|---|
| **user token** | short | Before a tenant is chosen: `GET /auth/tenants`, `POST /auth/switch-tenant` |
| **access token** | 15 min (`ACCESS_TOKEN_TTL`) | All tenant API calls |
| **refresh token** | 7 days (`REFRESH_TOKEN_TTL`) | `POST /auth/refresh` → new pair |

Each token is returned as `{ token, expires_at }`. Machine integrations use `X-API-Key` instead. That is not used by the UI.

### 3.2 Login flow

1. The user enters email and password.
2. The app calls `POST /auth/login` with `{ email, password, tenant_slug? }`. The response holds `user`, `user_token`, `memberships[]` and, sometimes, a `session` (an access/refresh pair).
3. Login returns a `session` when `tenant_slug` is given or when the user belongs to exactly one tenant.
   - **Back Office:** if there is no `session` and `memberships.length > 1`, show the **Tenant picker**. It lists each membership's tenant name, slug, status and default location. Picking one calls `POST /auth/switch-tenant { tenant_id }` with the user token.
   - **Web on a vanity domain** (`{slug}.app.com`): send `tenant_slug` automatically and skip the picker.
4. After login, call `GET /auth/me`. It returns `user`, `tenant_id`, `membership_id`, `location_scope`, `permissions[]` and `modules[]`, which drive the whole UI (§4).
5. Refresh the token silently about 60 s before `expires_at`, and also on any 401.
   - Run a single refresh at a time; queue the requests that arrive meanwhile.
   - If the refresh fails, log the user out.

**Storage:**
- **Back Office:** keep the access token in memory. Persist the refresh token in `localStorage` or, better, an httpOnly cookie behind a BFF, if one is added later.
- **POS (Electron):** the device is long-lived. Keep the refresh token in the main process, encrypted with Electron `safeStorage` (Windows DPAPI), and require a **cashier PIN or re-login per shift** (§6.2). The renderer only ever holds the short-lived access token.

### 3.3 Tenant switch

- The avatar menu offers **Switch organisation** when the user has more than one membership.
- Switching clears **all** query caches and stores and fetches `/auth/me` again. Data must never leak between tenants in the UI. The server enforces isolation with RLS, but stale client caches would still show the wrong data.

---

## 4. Permission and feature gating

The backend checks every route with `RequirePermission`, `RequireAnyPermission` and `RequireModule`. The UI mirrors those checks so it never shows a button that would return 403.

```ts
can('sales.void')               // permission check
canAny('inventory.view','inventory.adjust')
hasModule('fnb')                 // tenant feature module
<Gate perm="catalog.manage">…</Gate>
<Gate module="loyalty">…</Gate>
```

### 4.1 Permissions (from `iam.permissions`)

| Area | Permissions |
|---|---|
| Org / settings | `org.manage`, `org.policy_manage` |
| IAM | `iam.manage` |
| Catalog | `catalog.view`, `catalog.manage` |
| Pricing | `pricing.manage`, `pricing.promo_manage` |
| Inventory | `inventory.view`, `inventory.adjust`, `inventory.transfer`, `inventory.count` |
| CRM | `crm.view`, `crm.manage` |
| Sales / POS | `sales.sell`, `sales.view`, `sales.void`, `sales.refund`, `sales.discount_manual`, `sales.price_override`, `sales.setup` |
| Cash / fiscal | `cash.open_close`, `cash.pay_in_out`, `fiscal.reading` |
| Purchasing | `purchasing.manage`, `purchasing.approve`, `purchasing.receive` |
| Loyalty / stored value | `loyalty.manage`, `stored_value.manage` |
| F&B | `fnb.serve`, `fnb.kitchen`, `fnb.manage` |
| Integration / audit / reports | `integration.manage`, `audit.view`, `reports.view` |

### 4.2 Feature modules (from `platform.modules`, per tenant via `/auth/me` → `modules`)

| Module | UI effect when **off** |
|---|---|
| `retail_core` | Base. Always on |
| `fnb` | Hide Floor, Tabs, KDS, Reservations, Modifiers/Recipes tabs |
| `loyalty` | Hide the loyalty panel on POS and customer screens, and Loyalty in Back Office |
| `lot_tracking` | Hide lot/expiry columns, lot pickers and the "Expiring" report |
| `serial_tracking` | Hide serial capture on POS and receiving |
| `multi_currency` | Hide currency selectors; show the single currency |
| `franchise` | Hide inter-company documents, franchise royalty basis and policy screens |
| `fiscal_ph_bir` | Hide BIR fields on receipts and readings (VAT breakdown, SC/PWD capture, accumulated grand totals) |

### 4.3 Location scope

- A user's role assignments are attached to **org subtrees**; see `POST /iam/memberships/:id/roles` with `org_unit_id`.
- The server already filters data to the user's locations. A franchise cashier at STORE_014 only ever sees STORE_014.
- UI rules:
  - Location pickers list **only** what `GET /org/locations` returns. Never hard-code locations.
  - If the user has exactly one location, preselect it and hide the picker.
  - The global **location switcher** in Back Office (top bar) sets the default `location_id` filter for lists.

---

## 5. Back Office: information architecture and screens

**Layout:** a left sidebar grouped by domain, a top bar (tenant name, location switcher, global search, notifications, user menu) and a content area with page header, filters, table/detail and a side drawer for quick edits.

Each nav item renders only when its permission and module guards pass.

### 5.1 Navigation map

```
Dashboard
Sales            Sales · Returns · Cash sessions · Readings (X/Z) · Tenders
Catalog          Products · Site products · Categories · Units of measure · Tax categories
Pricing          Price lists · Promotions · Discount types · Price check
Inventory        Stock on hand · Movements · Adjustments · Transfers · Counts
                 Reservations · Replenishment · Lots & expiry* · Serials*
Purchasing       Suppliers · Supplier items · Purchase orders · Goods receipts
                 Supplier returns · Suggested orders · Inter-company* · Franchise royalty*
Customers        Customers · Groups · Loyalty* · Gift cards & store credit
F&B*             Floor plan · Tables & areas · Kitchen stations · Reservations
Reports          Daily sales · Daily tenders · Stock snapshot
Organisation     Org tree · Legal entities · Locations · Terminals · Document sequences
Access           Roles · Users (memberships)
Integrations     Webhooks · External IDs · Imports
Audit            Audit log · Business events
Settings         Tenant profile · Feature modules · Settings
(* = module-gated)
```

### 5.2 Screen catalogue

Each row lists the screen, the endpoints it uses, the guards it needs and the UX notes.

**Dashboard** (`reports.view`)
- Today's sales, tickets, average basket, tender mix, top items, low stock and expiring lots.
- Data: `GET /reports/daily-sales?group_by=`, `/reports/daily-tenders`, `/inventory/replenishment-status`, `/inventory/expiring-lots?days=30`.
- Reports are refreshed hourly by the worker. Show "Updated hh:mm" and a **Refresh** button that calls `POST /reports/refresh {from,to}`.

**Organisation** (`org.manage`)
- **Org tree:**
  - Data: `GET/POST/PATCH /org/units`, `POST /org/units/:id/move`.
  - A tree view (company → region → area → legal entity → store/warehouse) with drag-to-move. Confirm before a move, because it changes which roles cover the moved stores.
- **Legal entities:** `GET/POST /org/legal-entities` (company vs franchise, TIN, VAT registration).
- **Locations:** `GET/POST/PATCH /org/locations`. The form covers type (store/warehouse), timezone, address and parent legal entity.
- **Terminals:**
  - Data: `GET/POST /org/locations/:id/terminals`, `PATCH /org/terminals/:id`.
  - Status chips: pending → active → retired. A new terminal gets its receipt and return numbering automatically.
  - **Pair device:** `POST /org/terminals/:id/pairing-code` returns `{code: "ABCD-2345", expires_at}`.
    - The code is valid for 15 minutes and works once.
    - Show it large, with a countdown, plus a QR of the same code for the POS to scan.
    - Pairing activates a `pending` terminal (§6.1).
  - **Devices:** `GET /org/terminals/:id/devices` (name, app version, paired at, last seen) and `POST /org/devices/:id/revoke`.
    - Revoking signs the till out immediately.
    - Pairing a new device replaces the old one, because a terminal has one live device.
- **Document sequences:**
  - Data: `GET/POST /org/document-sequences`, `GET /org/terminals/:id/sequence-blocks`.
  - Shows the gapless numbering and the offline blocks reserved per terminal. Read-mostly; label it clearly as an audit-sensitive area.

**Access** (`iam.manage`)
- **Roles:**
  - Data: `GET/POST/PATCH /iam/roles`, `PUT /iam/roles/:id/permissions`.
  - The permission matrix is checkboxes grouped by area (§4.1), using the catalogue from `GET /iam/permissions`.
- **Users:**
  - Data: `GET /iam/memberships?q=`, `PATCH /iam/memberships/:id`, `GET/POST/DELETE /iam/memberships/:id/roles`.
  - The assignment table has role × org-unit scope (pick from the org tree), plus revoke.
  - **Add staff:** `POST /iam/memberships {email, display_name, employee_code, default_location_id, roles:[{role_id, org_unit_id}]}`.
    - A new email creates the person. The response then carries a `temporary_password`, shown once with a copy button.
    - An existing person keeps their password.
    - You can only grant roles whose permissions you hold yourself.
  - **POS PIN:** `PUT /iam/memberships/:id/pin {pin}` (4–8 digits) and `DELETE …/pin`.
    - The member needs an employee code first.
    - Weak PINs (1111, 1234) are rejected with `422`.
    - The list shows `has_pin`.
  - Rows with `is_platform_support: true` are time-boxed platform support access. Show them with a "Support" badge, read-only.

**Catalog** (`catalog.view`; edit needs `catalog.manage`)
- **Products list:** `GET /catalog/products?q=`, with search, category and status filters.
- **Product editor:**
  - Data: `POST/PATCH /catalog/products`, `POST /catalog/products/:id/variants`.
  - Tabs: General (type standard/service/bundle/recipe, base UOM, tax category, inventory mode); Variants (SKU, label, barcodes); Pricing (read-through to price lists); Modifiers/Recipe (fnb only); Tracking (lot/serial, module-gated).
  - Sends `version` and handles 409 (§2.4).
- **Categories, UOMs, tax categories:** `GET /catalog/categories`, `/catalog/uoms`, `/catalog/tax-categories`.
  - Tax categories include their current rates. The product form's tax picker uses this list (`tax_category_id` is required).
- **Site products** (which products each site carries and may sell):
  - **Mode:** tenant setting `catalog.ranged_by_default` (Settings, `org.manage`).
    - `true` (default): every product is carried everywhere unless de-ranged.
    - `false`, a "closed" assortment: a site sells only what is explicitly ranged on it or on a parent node (region, brand, HQ).
    - Show the mode at the top of the screen.
  - **Per-site list:** `GET /catalog/locations/:id/products?q&category_id&available_only&overrides_only&page`.
    - One row per variant, with `is_available` (what the POS may ring up), `is_ranged`, `is_sellable` and the site's own override (`site_is_ranged`, `site_is_sellable`).
    - Inherited values show a small "from HQ / region" hint; a site's own override is shown in bold.
  - **Edit:** `PUT /catalog/assortments {location_id | org_unit_id, items:[{variant_id, is_ranged, is_sellable, is_purchasable, display_name, sort_order}]}` (`catalog.manage` at that node; up to 500 items).
    - Each item is the node's full override: `null` inherits from the parent node.
    - Use `org_unit_id` to set a whole region at once; the nearest node wins, field by field.
    - Bulk UI: select rows, then **Carry here / Do not carry / Stop selling / Inherit**.
  - **Overrides list:** `GET /catalog/assortments?location_id|org_unit_id&variant_id`. **Inherit** is `DELETE /catalog/assortments/:id`, which keeps the row with every field `null` so POS feeds see the change.
  - A product's detail page gets a **Sites** tab: the same data per variant across sites (`GET /catalog/assortments?variant_id=`).
  - An org policy that locks overrides below a node makes saves fail with `403 POLICY_VIOLATION`; show that message.
  - The POS enforces the same rule: `POST /sales/sales` returns `422` for an item that is not available at the site.

**Pricing** (`pricing.manage`)
- **Price lists:**
  - Data: `GET/POST /pricing/price-lists`, `.../:id/assignments`, `.../:id/items?current=true`, `POST .../:id/items`.
  - Prices are **dated rows**: adding a price creates a new effective-dated row. The UI shows a timeline/history per item and never edits a past row in place.
- **Price check:** `GET /pricing/resolve?location_id&variant_id&uom_id&qty` shows which list or rule won and why.
- **Promotions / discount types:** `GET /pricing/promotions?active_only=`, `GET /pricing/discount-types`.

**Inventory** (`inventory.view` plus the action permissions)
- **Stock on hand:** `GET /inventory/balances?location_id&non_zero=true`. Columns: on hand, reserved, available, cost. The lot breakdown is module-gated.
- **Movements:** `GET /inventory/movements`. An immutable ledger; filter by item, location, doc type and date.
- **Document screens** follow the shared **document pattern** (§5.3):
  - Adjustments (`inventory.adjust`): `GET/POST /inventory/adjustments`, `.../:id/post`, `.../:id/reverse`.
  - Transfers (`inventory.transfer`): `POST /inventory/transfers`, `.../:id/ship`, `.../:id/receive` (partial receive per line), `.../:id/cancel`.
  - Counts (`inventory.count`): create → `start` (freezes system qty) → `PUT entries` → `submit` → `post` / `cancel`. The counting UI is a scanner-friendly grid that can be used on a phone.
- **Reservations, replenishment:**
  - Data: `GET/POST /inventory/reservations`, `.../release`; `GET/PUT /inventory/replenishment-rules`, `GET /inventory/replenishment-status`.
  - Low-stock rows link to **Create suggested PO**.
- **Lots and serials** (module-gated): `GET/POST /inventory/lots`, `PATCH .../status` (quarantine), `/inventory/expiring-lots?days=`, `/inventory/serials`.
- **Reason codes:** `GET/POST /inventory/reason-codes`.

**Purchasing** (`purchasing.*`)
- **Suppliers and supplier items:** `GET/POST/PATCH /purchasing/suppliers`, `/purchasing/supplier-items` (cost, MOQ, pack multiple, preferred).
- **Purchase orders:**
  - Data: `POST /purchasing/purchase-orders` → `approve` (`purchasing.approve`) → receipts → `close`.
  - Show received vs ordered per line with progress bars.
- **Goods receipts** (`purchasing.receive`):
  - Data: `POST /purchasing/goods-receipts` (with `post` true/false), `.../:id/post`.
  - Pick a PO and prefill the lines. Lot and expiry capture are module-gated.
- **Supplier returns:** `POST /purchasing/supplier-returns`, `.../:id/post`.
- **Suggested orders:** `POST /purchasing/suggested-orders {location_id}` turns replenishment status into draft POs for review.
- **Inter-company / royalty** (franchise module): `GET /purchasing/intercompany-documents`, `/purchasing/franchise-sales-basis`.

**Sales** (`sales.view`)
- **Sales:**
  - Data: `GET /sales/sales?location_id&terminal_id&customer_id&status&from&to&doc_no`, `GET /sales/sales/:id`.
  - The detail page has a receipt-style view, payments, discounts with captured SC/PWD data, a void reason and a **Reprint** action.
  - **Void** needs `sales.void` and a reason.
- **Returns:** `GET /sales/returns`, `GET /sales/returns/:id`. A return is created from the sale detail via **Return items** (`sales.refund`).
- **Cash sessions:** `GET /sales/cash-sessions?status=open|closed|reconciled`. The detail shows expected vs counted cash and the over/short.
- **Readings:** `GET /sales/readings?terminal_id&reading_type=x|z`, `GET /sales/terminals/:id/fiscal-counters`.
- **Tenders** (`sales.setup`): `GET/POST /sales/tender-types`, `PUT /sales/location-tenders`. A per-location enablement matrix.

**Customers**
- **Customers:**
  - Data: `GET /crm/customers?q`, `GET/POST/PATCH /crm/customers/:id`.
  - **Anonymize** (`crm.manage`) is a data-privacy action. Use a destructive confirm dialog that requires typing the customer name.
- **Groups:** `GET/POST /crm/customer-groups`.
- **Loyalty** (module):
  - Data: `GET/POST /loyalty/programs`, `GET /loyalty/accounts?customer_id`, `GET /loyalty/accounts/:id` (with ledger), `POST .../adjust`, `POST /loyalty/expire`.
- **Gift cards and store credit:**
  - Data: `GET /stored-value/accounts?account_no`, `POST /stored-value/accounts`, `.../load`, `.../adjust`, `PATCH .../status`.
  - The card number is shown **once, prominently** at issuance, with a print/copy action.

**F&B setup** (module `fnb`, `fnb.manage`)
- Areas and tables: `GET/POST /fnb/areas`, `/fnb/tables`.
- **Floor plan editor:** drag tables, which sets `pos_x` and `pos_y`.
- Kitchen stations: `GET/POST /fnb/stations`, with a category → station routing picker.
- Reservations: `GET/POST /fnb/reservations?location_id&date`, `PATCH .../status`, `POST .../seat`. Show a day timeline per table.

**Integrations** (`integration.manage`)
- **Webhooks:**
  - Data: `GET/POST/PATCH/DELETE /integration/webhooks`, `POST .../rotate-secret`, `GET .../deliveries`.
  - The **secret is shown once** on create and rotate. Use a copy-to-clipboard modal with "I've saved it".
  - The delivery log shows status, attempts and the response code.
- **External IDs:** `GET/PUT/DELETE /integration/external-refs`.
- **Imports:**
  - Data: `POST /integration/imports` (multipart: `type` = products | prices | opening_stock, plus a file), `GET /integration/imports`, `/:id`.
  - Upload wizard: pick a type → download the template CSV (see `docs/postman/samples`) → upload → a job page with progress and **row-level errors** you can download.

**Audit** (`audit.view`)
- Data: `GET /audit/logs?entity_type&...`, `GET /audit/business-events`.
- The row diff viewer shows old → new JSON, with user, terminal, IP and request_id.

**Settings**
- Data: `GET /tenant`, `GET /tenant/features`, `GET/PUT/DELETE /tenant/settings/:key` (`org.manage` to write).
- Settings are key/value with JSON values. Render known keys with typed inputs: `pos.offline_max_hours` (number), `pos.offline_pin_login` (on/off), `catalog.ranged_by_default` (open / closed assortment).

### 5.3 Shared "document" pattern

Adjustments, transfers, counts, POs, receipts, supplier returns and readings all follow **draft → posted (locked) → reversed/cancelled**. After posting, the server locks the document; it can no longer be edited.

One reusable `DocumentPage` component:

- A header with the doc number, status chip, location(s), created/posted by and timestamps.
- A line grid that is editable only in `draft`. It supports scanner input to add lines and keyboard navigation.
- A **primary action bar** that changes with status: Save draft · Post · Ship · Receive · Approve · Reverse · Cancel. Each action is guarded by its own permission.
- **Posting is irreversible.** Show a confirm dialog with a summary, e.g. "Posting adds 20 pcs at WAREHOUSE". The only undo is **Reverse**, which creates an offsetting document; show it linked.
- An activity timeline from audit and business events.
- Every post/ship/receive call carries an `Idempotency-Key`, so a double-click or retry is safe.

### 5.4 Back Office UX rules

- **Tables:**
  - Sticky header, column chooser, density toggle, filters held in the URL, CSV export of the current view, and keyboard row navigation.
  - Paginate with `has_more` (§2.5).
- **Forms:** validate on the client with Zod (mirroring the server rules), but always render server `fields[]` errors.
- **Empty states:** each empty state names the next action, e.g. "No terminals yet, add one to start selling".
- **Destructive actions** (void, anonymize, delete webhook, revoke role) use red confirm dialogs that say what happens.

---

## 6. POS Terminal: offline-first design

Plan.md requires offline POS. The backend supports it with:

- client-generated UUIDv7 IDs;
- `client_txn_id` de-duplication: re-posting the same sale returns `duplicate: true` and the original `sale_id`;
- per-terminal **receipt number blocks**;
- incremental catalog sync;
- a batch `POST /sales/sync` endpoint.

### 6.1 Device setup (one-time)

1. **Pair.** On first launch the POS shows "Enter pairing code" (or scans its QR). A manager generates the code in Back Office → Terminals, or a platform admin does it in the console.
   - The POS calls `POST /devices/pair {code, device_name, app_version, fingerprint}`, with no login and rate limits applied.
   - The response holds `device_key` **once**, plus the boot `context`: tenant, terminal, location, timezone, currency and modules.
   - Store the key with `safeStorage` in the main process. Errors: `400` for an invalid, used or expired code; `403` for an inactive tenant.
2. **Boot.** On every start, call `GET /devices/me` with the header `X-Device-Key`. It returns the same context and records a heartbeat.
   - A `401` here means the device was unpaired: wipe local credentials and return to step 1. Keep the outbox and sync it first, if possible.
3. **Sign in.** The cashier signs in on the device with `POST /devices/login` (`X-Device-Key`), in one of two ways:
   - `{employee_code, pin}`, the quick path;
   - `{email, password}`.

   The result is a normal tenant token pair, used for all API calls together with `X-Terminal-ID`.
   - A member who isn't assigned to the terminal's store gets `403`.
   - Five wrong PINs lock PIN sign-in for 15 minutes, so offer the password path.
4. **Initial sync** into the local store (SQLite in Electron):
   - `GET /catalog/changes/{products,variants,barcodes}?since=0&limit=500`, looping on `next_cursor` until done.
   - Price list items for the location's price list.
   - **Site availability:** `GET /catalog/changes/availability?location_id=&since=0`, looping on `next_cursor`. Hide or refuse items with `is_available: false`.
     - If `ranged_by_default` differs from the cached value, discard the cache and re-pull from `since=0`.
   - **Offline roster:** `GET /devices/roster` (`X-Device-Key`), see §6.5.
   - `GET /pricing/discount-types` and `/pricing/promotions?active_only=true`.
   - `GET /sales/locations/:id/tenders`.
   - Recent customers (optional).
   - F&B: tables and stations.
5. Reserve an **offline receipt block**: `POST /org/document-sequences/:seq/blocks {terminal_id, size}`. Refill when fewer than about 20% of the numbers remain.

### 6.2 Shift flow

```
Cashier PIN sign-in (POST /devices/login) → Open cash session → Sell … → (X reading) → Close session (count cash) → Z reading (end of day)
```

- **Open:** `POST /sales/cash-sessions {terminal_id, opening_float}` (`cash.open_close`). Selling is blocked until a session is open.
- **Pay-in / pay-out:** `POST /sales/cash-sessions/:id/operations {type, amount, reason}` (`cash.pay_in_out`).
- **X reading:** `POST /sales/cash-sessions/:id/x-reading` (`fiscal.reading`). A mid-shift report, printable.
- **Close:**
  - The cashier enters counted cash, ideally as a denomination counter (₱1000 × n …). The app then calls `POST .../close {counted_cash}`.
  - **Blind close is recommended:** hide the expected amount from `GET /sales/cash-sessions/:id` (`expected_now`) until after the count. Then show the over/short.
- **Z reading:** `POST /sales/terminals/:id/z-reading {business_date}`. End of day, printable, BIR format when `fiscal_ph_bir` is on.

### 6.3 Selling screen layout (landscape tablet)

```
┌───────────────────────────────────────────────┬──────────────────────────────┐
│ [Search / scan…]          [Customer ▾] [⋯]   │  BASKET                      │
├───────────────────────────────────────────────┤  2 × Cola 330ml       70.00  │
│ Category tabs: Beverages | Snacks | Apparel   │  1 × Milk tea         95.00  │
├───────────────────────────────────────────────┤      + Pearls         15.00  │
│ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐           │  ──────────────────────────  │
│ │ Cola │ │ Tea  │ │Burger│ │ Tee  │  product  │  Subtotal            180.00  │
│ │35.00 │ │95.00 │ │ …    │ │ …    │  grid     │  Discount (SC)       -…      │
│ └──────┘ └──────┘ └──────┘ └──────┘           │  VAT                  …      │
│  …                                            │  TOTAL               ₱180.00 │
├───────────────────────────────────────────────┤ [Hold] [Discount] [  PAY  ]  │
│ ● Online · Shift #12 · Maria (cashier)        │                              │
└───────────────────────────────────────────────┴──────────────────────────────┘
```

**Input:**
- **Scanning:** the barcode scanner works in HID keyboard mode with a global listener. The app looks the barcode up in the local store first, then falls back to `GET /catalog/scan/:barcode?location_id=`.
- **Weighed items** (`is_weighed`): take the qty from the scale or a numeric keypad, with 3 decimals.
- **Price:** shown from the local price cache. When online, the authoritative basket total comes from `POST /pricing/quote`, called debounced after basket changes. When offline, the app computes the price locally from cached rules.

**Line actions** (long-press or swipe):
- qty and remove;
- **price override** (`sales.price_override`, only when `allow_price_override` is set);
- **manual discount** (`sales.discount_manual`);
- notes;
- lot/serial picker (module-gated).

**SC / PWD discount** (fiscal_ph_bir): a discount-type sheet that captures the **ID number and name**, sent as `discounts[].captured`. The receipt shows the VAT-exempt amounts.

**Age-restricted items** (`age_restricted_min`): show a blocking "Verify customer age" prompt.

**Customer:** attach by search or phone. When loyalty is on, show points and tier. This is needed for points, store credit and the customer's name on the receipt.

**Hold / recall:** park the basket locally. Several held baskets are allowed.

### 6.4 Payment sheet

- **Tenders:** tender buttons come from `/sales/locations/:id/tenders`: Cash, Cash USD, Card, GCash, Gift card, Store credit, Points.
- **Split payment:** allow several payments, show the remaining balance large, and enable **Complete** only when paid ≥ total.
- **Cash:** quick-amount chips (exact, ₱100, ₱500, ₱1000). The change is calculated and shown **very large**.
  - Only tenders with `allows_change` give change.
  - With a USD tender, change is given in PHP; show the conversion line.
- **Card / e-wallet:** capture the `reference`, `card_last4` and `auth_code`. Integrate a terminal SDK later.
- **Gift card / store credit:** scan or enter the number, look it up with `GET /stored-value/accounts?account_no=` and show the balance, then send `stored_value_account_id`.
- **Complete:**
  - Calls `POST /sales/sales`. The body carries `client_txn_id` (generated when the basket started), `terminal_id`, `cash_session_id`, the lines, the payments and the customer.
  - The result holds `sale_id`, `doc_no`, `total`, `change` and `warnings`. Print the receipt, open the drawer and show the change screen until the next scan.
- **Errors:**
  - A `422` short payment keeps the sheet open with the message.
  - A network error or timeout **does not fail the sale**: it goes to the offline outbox (§6.5).

### 6.5 Offline mode

**Connectivity state.** A heartbeat to `GET /health/ready` every 15 s, plus the browser online/offline events and request failures.

- Show a persistent status pill: **● Online**, **◐ Syncing (n)** or **○ Offline (n queued, oldest 12 min)**.
- `pos.offline_max_hours` (tenant setting) caps offline time. Warn at 75% and **block new sales** when the limit is passed, with a manager message.

**Offline sale.** The same flow, but:

1. The receipt number comes from the local block; send it as `doc_no`.
2. The app sets `is_offline: true`, `captured_at` (device time) and `business_date`.
3. The full payload is written to the local **outbox** (SQLite, in the main process) in the same transaction that clears the basket.
4. The app prints an "offline" receipt marker if the fiscal rules require one.

**Sync engine** (runs in the Electron main process, so it keeps working while the UI reloads or is minimised):

- Drain the outbox in order with `POST /devices/sync {batch_id, sales:[…]}` (`X-Device-Key`, up to 1000 per batch). The device key authenticates the upload, because the cashier's token may have expired while offline.
  - Every sale must carry `cashier_membership_id`: the member who signed in with their PIN. A missing or unknown cashier returns `422`, with the failing `sales[i]` in `error.fields`.
  - The terminal decides the site; any `location_id` or `terminal_id` in a sale is ignored.
  - A cashier who is online can still use `POST /sales/sync {terminal_id, batch_id, sales}`. A sale without a cashier is then credited to the uploader.
  - Returns and voids are sent through their own endpoints.
- **The same `client_txn_id` is always safe to resend.** A duplicate returns the original `sale_id`. So the engine only removes an item once the server acknowledges it.
- Read the per-sale `results` from the batch and surface any `warnings`, e.g. `price_mismatch` when the device price differed (Plan.md: "accept the device price; flag it"). Show these in a **Sync issues** list for a supervisor.
- Back off on failure (1 s, 2 s, 5 s, 30 s, …), and never drop data.
- Pull catalog and price deltas with `GET /catalog/changes/:entity?since=<last_cursor>` each cycle while online.

**Offline sign-in.** The device keeps an encrypted roster, refreshed on every online start, after PIN changes and at least every few hours. It comes from `GET /devices/roster`:

```json
{ "valid_until": "…", "offline_pin_enabled": true, "max_failed_attempts": 5,
  "members": [{ "membership_id": "…", "display_name": "…", "employee_code": "C001",
                "pin_hash": "$argon2id$v=19$m=65536,t=3,p=2$…", "permissions": ["sales.sell", "cash.open_close"] }] }
```

- **Offline:** the cashier enters employee code + PIN, and the POS verifies the PIN locally against `pin_hash`. In Electron, use the `argon2` npm package in the main process. Gate actions with the member's `permissions`, which are the ones held at this site.
- **Local lockout:** after `max_failed_attempts` failures, lock that member on the device for 15 minutes.
- **Expiry:** after `valid_until`, wipe the roster and refuse offline sign-in until the device is back online.
- **Disabled:** when `offline_pin_enabled` is false (tenant setting `pos.offline_pin_login`), no hashes are sent. Show "Offline sign-in is disabled".
- **Back online:** the cashier signs in again with `POST /devices/login` to get a token, and the outbox drains through `/devices/sync`.

**Must work offline:** scan, sell, cash/card-reference payments, hold/recall, print, reprint the last receipt, and the X reading from local data (marked as provisional).

**Needs online:**
- gift card / store credit balance checks;
- returns of sales from other terminals;
- Z reading;
- customer creation (alternatively, queue it with a client UUID).

Disable these with the tooltip "Requires connection".

### 6.6 Void, return and supervisor override

- **Void:** `POST /sales/sales/:id/void {reason}` (`sales.void`) on the current session's sales, with a reason picker.
- **Return:**
  - Scan the receipt barcode or search by `doc_no` to find the original sale. Select lines and quantities (≤ the remaining returnable quantity) and set restock true/false.
  - Calls `POST /sales/returns` with refund tenders. It needs `sales.refund`.
- **Supervisor override:** when a cashier hits a `403` or a permission-gated action (void, refund, price override, manual discount, pay-out), show a **Supervisor PIN/login** modal.
  - The supervisor authenticates with `POST /devices/login {employee_code, pin}` on the same device. Keep their token in memory for that one action only.
  - The action is performed with the supervisor's token, and their membership is recorded (e.g. `discounts[].approved_by`).
  - Afterwards, return to the cashier's session automatically.

### 6.7 Hardware and printing (Electron main process)

All device access goes through `window.pos.*` (§1.1). The renderer never touches the hardware directly.

- **Receipt printer** (ESC/POS):
  - Connect over USB, serial, or network (raw TCP 9100) with `node-thermal-printer`, `usb` or `serialport`. As a fallback, use the Windows printer driver with silent printing (`webContents.print({ silent: true })`) on a hidden receipt window.
  - The printer is picked once per device in a Settings → Hardware screen, with a **Test print** button.
  - Templates: sale receipt, return receipt, X/Z reading, cash count, kitchen chit (fallback).
  - BIR fields when `fiscal_ph_bir` is on: TIN, MIN/serial, VAT breakdown (vatable, VAT-exempt, zero-rated, VAT), SC/PWD details and the accumulated grand total on Z.
- **Cash drawer:** kicked by an ESC/POS pulse through the receipt printer. It opens after a cash sale or pay-in/out, or by **No sale** (permission and audit needed; the reason is entered locally).
- **Customer display:** a second `BrowserWindow` on the second monitor, fed over IPC, showing the basket and change.
- **Scale:** `serialport` in the main process, with a keypad fallback.
- **Barcode scanner:** HID keyboard mode needs no driver. Serial scanners go through `serialport`.

### 6.8 POS UX rules

- **Touch targets** are at least 48 px, primary actions at least 64 px, and the PAY button is the largest element.
- A full sale must be possible with **scanner and keyboard only**: F-keys for Pay, Hold, Customer, Discount.
- **Speed:** a scan must add a line in under 100 ms from the local store, with no spinner on the sell screen. Network calls never block adding items.
- **Feedback:** a distinct sound plus a flash for scan OK, not found and error.
- **Contrast:** high contrast for bright stores. The dark theme is optional and kept for bars and restaurants.
- **Auto-lock:** after N minutes idle, lock to the PIN screen, keeping the basket.

---

## 7. F&B: floor, tabs and kitchen display (module `fnb`)

### 7.1 Server / floor (POS app, `fnb.serve`)

- **Floor view:**
  - Data: `GET /fnb/tables?location_id` drawn with `pos_x`/`pos_y`, one tab per dining area.
  - Table colours by status: available, occupied (`open_order_id`), reserved, dirty/blocked. Show covers and elapsed time on occupied tables.
- **Tap a table:**
  - Available: open a tab with `POST /fnb/orders {table_id, covers, terminal_id}`.
  - Occupied: open its tab (`GET /fnb/orders/:id`).
- **Tab screen:** the product grid plus an item list grouped by **course**.
  - Add items: `POST /fnb/orders/:id/items {items:[{variant_id, qty, modifiers[], course, notes}]}`. The modifier sheet is required when a product has modifiers; for example, Pearls is an option on Milk tea.
  - **Fire:** `POST /fnb/orders/:id/fire {course?}` sends the items to the kitchen. Fire status per item: pending, fired, ready.
  - **Void item:** `POST /fnb/items/:id/void` with a reason (supervisor override applies).
  - **Cancel tab:** `POST /fnb/orders/:id/cancel`.
  - **Pay:** `POST /fnb/orders/:id/close {client_txn_id, payments[]}` (also needs `sales.sell`). The payment sheet is the same as §6.4; this posts a normal sale.
  - After paying, mark the table available or dirty: `PATCH /fnb/tables/:id/status`.
- **Reservations at the host stand:** `GET /fnb/reservations?date`, then **Seat** with `POST /fnb/reservations/:id/seat`, which opens a tab on the table.

### 7.2 Kitchen Display (KDS app, `fnb.kitchen`)

- Setup: pick the location, then the **station** (`GET /fnb/stations`).
- **Ticket board:** `GET /fnb/kitchen-tickets?station_id`, polled every 3–5 s (server push is not available yet).
  - Ticket cards show: table code, ticket no, course, age timer (colour shifts at 5 and 10 min), and items with modifiers and notes.
  - Columns: New → In progress → Ready. **Bumped** tickets drop off the board.
- **Actions:** tap to start, tap Ready, swipe to **Bump**, each calling `POST /fnb/kitchen-tickets/:id/status {status}`. Provide **Recall last bumped**.
- **Display:** large type (minimum 20 px items, 32 px table code), readable at 2 m, touch-only.

---

## 8. Design system

### 8.1 Tokens

Define tokens as CSS variables, shared by all apps:

- **Colour:** neutral scale; brand primary; semantic success/warning/danger/info.
  - **Status colours for documents and tables:** draft = neutral, posted = success, reversed/voided = danger-muted, pending = warning, offline = amber.
  - Light and dark themes.
- **Type:** an Inter-class sans-serif, with **tabular numerals for all amounts** (`font-variant-numeric: tabular-nums`). Scale: 12/14/16/20/24/32/48. The POS totals and change use 48+.
- **Spacing:** a 4 px grid. Radius 6/10/16. Elevation in 3 levels.
- **Density modes:** `compact` (Back Office tables), `comfortable` (default) and `touch` (POS/KDS: larger hit areas).

### 8.2 Core components

- **Inputs:** `MoneyInput` (decimal string, currency suffix), `QtyInput` (UOM-aware), `NumericKeypad`, `BarcodeInput`.
- **Pickers:** `LocationPicker`, `OrgTreePicker`, `VariantPicker` (search + scan), `CustomerPicker`, `DateRange`.
- **Data display:** `DataTable` (server pagination via `has_more`), `StatusChip`, `DocumentHeader`, `LineGrid`, `Timeline`, `JsonDiff`.
- **Gates and dialogs:** `Gate` (permission/module), `ConfirmDialog` (normal/destructive), `SecretRevealModal`, `ConflictDialog` (409).
- **App chrome:** `Toast` (with request id), `EmptyState`, `OfflineBanner`, `SyncStatusPill`.
- **POS and KDS:** `ProductTile`, `BasketLine`, `PaymentSheet`, `ChangeDue`, `TableTile`, `TicketCard`.

### 8.3 Accessibility and localisation

- WCAG 2.1 AA contrast, full keyboard support in Back Office, visible focus rings, and ARIA on custom widgets.
- Never use colour alone for status; always add a label or icon.
- Locale-aware number, date and currency formatting.
- The UI strings are English first, with all copy externalised for Filipino and other locales later.

---

## 9. Frontend architecture details

### 9.1 API client (`packages/api-client`)

- Generate the TypeScript types from the Go DTOs, which are kept in sync with `docs/postman` and `docs/ARCHITECTURE.md`. Consider adding an OpenAPI export to the backend later.
- A single `request()` handles all of the following:
  - base URL and auth header;
  - `X-Terminal-ID`;
  - an `Idempotency-Key` on mutations (key passed in by the caller);
  - unwrapping the envelope into `ApiError`;
  - 401 → refresh → retry once;
  - a timeout of 30 s, matching the server's `REQUEST_TIMEOUT`.
- One query-key factory per module, e.g. `['catalog','products',filters]`. Invalidate on mutation success, and **clear all keys on tenant switch**.

### 9.2 Routing and guards

- Route metadata looks like `{ perm?: string | string[], anyPerm?: string[], module?: string }`. The router guard checks the session and redirects to a 403 page.
- Lazy-load each Back Office module as its own chunk, so the POS bundle stays small.

### 9.3 POS local data (`packages/offline`)

`packages/offline` defines an `OfflineStore` interface. It has two implementations:

- **Electron (production):** SQLite with `better-sqlite3` in the main process, reached through `window.pos.db`. The database file lives in `app.getPath('userData')`. Back it up on every Z reading.
- **Browser (development / fallback):** Dexie over IndexedDB.

The tables are the same in both:

| Table / store | Contents | Source |
|---|---|---|
| `catalog_products`, `catalog_variants`, `catalog_barcodes` | Synced master data + `change_seq` | `/catalog/changes/*` |
| `prices` | Current price items for the location's list | `/pricing/price-lists/:id/items?current=true` |
| `tenders`, `discount_types`, `promotions` | POS configuration | `/sales/locations/:id/tenders`, `/pricing/*` |
| `sequence_block` | Next number, range end | `/org/document-sequences/:id/blocks` |
| `outbox` | Unsent sales/returns/ops (FIFO) | Local |
| `held_baskets`, `session`, `settings` | Local state | Local |
| `sync_meta` | Cursors per entity, last sync time | Local |

Encrypt the token and customer PII at rest. In Electron, keep the database key in `safeStorage`. In the browser fallback, use WebCrypto with a key derived from the device pairing.

### 9.4 Real-time

- The API has no websocket yet. Poll the KDS (3–5 s), the dashboard (60 s) and the import job page (2 s while running).
- The backend has an outbox and webhooks. A future SSE/websocket gateway can push `sale.*`, `inventory.*` and `fnb.*` events, so keep the data layer ready for push-invalidations.

### 9.5 Testing

- **Unit tests:** money/decimal maths, the price fallback, and the outbox/sync state machine (including resend → duplicate).
- **Contract tests:** run against the local API (`ENVIRONMENT=local`, seeded DB). Requests can be lifted from `docs/postman`.
- **E2E (Playwright, which can also drive the Electron build through `_electron.launch`):** login and tenant pick; a product CRUD with a 409 conflict; a full POS shift (open → sell cash/card/SC → void → return → close → Z); offline sell → reconnect → sync; F&B tab → fire → KDS bump → pay.
- **Seed accounts:** `owner@demo.test` has all permissions; `cashier@xyz.test` is limited to franchise STORE_014. The password is `Passw0rd!`.

---

## 10. Build phases (frontend)

| Phase | Scope | Backend ready |
|---|---|---|
| F0 | Monorepo, design tokens/components, API client, auth (login, tenant picker, refresh, `/auth/me` gating); **Electron shell skeleton** (static-export loading, preload bridge, security baseline, signed installer + auto-update pipeline) | ✅ |
| F1 | Back Office: Organisation, Access, Catalog, Pricing, Settings | ✅ |
| F2 | Back Office: Inventory documents, Purchasing, document pattern | ✅ |
| F3 | **POS online** (in Electron): device pairing, shift, sell, payments, void/return, readings, ESC/POS printing, cash drawer | ✅ |
| F4 | **POS offline**: SQLite store and sync engine in the main process, outbox, receipt blocks, sync issues, offline limits | ✅ |
| F5 | CRM, Loyalty, Gift cards in Back Office + POS panels | ✅ |
| F6 | F&B: floor plan editor, tabs, KDS, reservations | ✅ |
| F7 | Reports dashboard, Audit viewer, Integrations (webhooks, imports wizard) | ✅ |
| F8 | Hardening: a11y audit, i18n, performance budgets (POS cold start < 3 s on the target till, scan-to-line < 100 ms), staged auto-update rollout, kiosk mode | — |
| F9 | **Platform Console** (§11): tenants, provisioning wizard, modules and plans, support sessions, terminals and pairing, admins, audit | ✅ |

---

## 11. Platform Console (super admin app)

The console is how *you* (the SaaS operator) onboard and support customers. It is a separate Next.js app on its own domain, and it never shares a session or cookie with the Back Office.

### 11.1 Sign-in and roles

- **Tokens:**
  - `POST /platform/auth/login {email, password}` returns a `platform` access token (15 min), a refresh token (12 h) and the admin profile.
  - Refresh with `POST /platform/auth/refresh`.
  - Platform tokens work **only** on `/platform/*`, and tenant tokens are rejected there. Keep them in separate stores.
- **Roles** (`admin.role`), used to gate the UI:

  | Role | Can |
  |---|---|
  | `super_admin` | Everything, including managing console admins |
  | `support` | Read, provision tenants, open support sessions, pair or unpair devices, change modules and tenant status |
  | `billing` | Read, plans, subscriptions, modules and tenant status |

- Every console action is written to the console audit log, `GET /platform/audit`.
- **Billing is manual.** The console records payments; nothing charges cards. An hourly job moves subscriptions along by itself:
  - **Trial or period end:** a trial or paid period that ends without a payment becomes `past_due`. The tenant keeps working during the plan's `grace_days`, and the UI should show a warning.
  - **Grace over:** after the grace period the subscription becomes `expired`, and the tenant is suspended with `suspended_reason: billing`.
  - **Scheduled cancellation:** at the period end it cancels the subscription and suspends the tenant (`suspended_reason: cancelled`).
  - **Payments:** recording a payment extends the period and lifts a `billing` or `cancelled` suspension, never a `manual` one.
- **Plan limits are enforced by the API.** Adding a store or terminal over the limit, or switching on a module outside the plan, returns `422` with the reason, for example "plan limit reached: the subscription allows 3 stores / warehouses". The Back Office should show that message with an "Upgrade" hint.

### 11.2 Screens

| Screen | Endpoints | Notes |
|---|---|---|
| **Dashboard** | `GET /platform/overview` | KPI tiles: tenants by status, subscriptions by status, **MRR** per currency (active, monthly-normalised), payments and tenant sales in the last 30 days, new tenants this month, devices seen in 24 h. Three action lists: **trials ending in 7 days**, **renewals due in 7 days**, **past due**, each with days-to-end and a link to the tenant's Subscription tab. Also a tenants-by-plan breakdown |
| **Subscriptions** | `GET /platform/subscriptions?status=live\|trialing\|active\|past_due\|cancelled\|expired&plan_code&ending_within_days&page` | Cross-tenant table: tenant, plan, status, period end, grace end (past due), price, add-ons, "cancels at period end" badge |
| **Tenants** | `GET /platform/tenants?q&status&page` | Columns: name/slug, status, plan, locations, terminals, paired devices, members. Filters in the URL |
| **Tenant detail** | `GET /platform/tenants/:id` | Tabs: Overview (owners, subscription), Modules, Terminals & devices, Support sessions, Audit |
| **Provision wizard** | `POST /platform/tenants` | See §11.3 |
| **Edit tenant** | `PATCH /platform/tenants/:id {version, name, status, default_timezone, default_locale}` | Status: trial → active → suspended → closed. Suspending signs everyone out (confirm by typing the slug). `409` → reload (§2.4) |
| **Modules** | `PUT /platform/tenants/:id/features {modules:[{code, enabled}]}` | Toggle list from `features[]` (`retail_core` is locked on). Dependency errors come back as `422` with a message |
| **Plans** | `GET /platform/plans`, `POST /platform/plans`, `PATCH /platform/plans/:id {version, name, description, price, currency_code, billing_period, trial_days, grace_days, limits, included_modules, is_active}` | Plan editor. `limits` keys: `max_locations`, `max_terminals` (enforced), `max_staff` (reported only). Changing limits or modules applies to every tenant on the plan at once, so confirm and show the tenant count. `is_active: false` retires the plan: existing tenants keep it, but it can't be chosen. `409` means stale `version` |
| **Subscription tab** | `GET /platform/tenants/:id/subscription` (`current`, `history`, `events`, `payments`) | Header: plan, status chip, period end, grace end, price. Actions (role `billing`): **Change plan** `PUT …/subscription {plan_code, status?, current_period_end?, apply_modules}`; **Extend** `POST …/subscription/extend {until, reason}`; **Cancel** `POST …/subscription/cancel {at_period_end, reason}` (immediate cancel suspends the tenant, so use a destructive confirm); **Reactivate** `POST …/subscription/reactivate {current_period_end?}`; **Record payment** `POST /platform/tenants/:id/payments {amount, currency_code, periods, method, reference, paid_at, notes}`. A timeline shows `events` (created, plan_changed, payment, past_due, expired, cancel_scheduled, cancelled, reactivated, limits_changed, extended), with who did it ("lifecycle" when the actor is null). Payments: `GET /platform/tenants/:id/payments` |
| **Deal (limits & add-ons)** | `PUT /platform/tenants/:id/subscription/limits {limit_overrides: {max_terminals: 2, max_locations: null}, addon_modules: [...], notes}` | Per-tenant overrides on top of the plan (`null` removes one). `addon_modules` replaces the list. A module can be switched on only if it is in the plan or an add-on |
| **Usage tab** | `GET /platform/tenants/:id/usage` | Bars of used vs limit for stores, terminals and staff (`over_limit` in red; staff is a soft limit). Also paired devices, products, sales today and 30 days by currency, last sale, last device seen. Modules: enabled, allowed and `outside_plan` (enabled but no longer covered, e.g. after a downgrade) |
| **Settings tab** | `GET /platform/settings/catalog`, `GET /platform/tenants/:id/settings`, `PUT …/settings/:key {value}`, `DELETE …/settings/:key` | Typed inputs from the catalog (bool switch; number with min/max), with "default" badges and a **Reset** action. Wrong types or out-of-range values return `422` with `fields[0].message` |
| **Terminals & devices** | `GET /platform/tenants/:id/terminals`, `POST …/terminals/:terminalId/pairing-code`, `POST …/devices/:deviceId/revoke` | One row per terminal showing its device, last seen, app version and whether a code is open. "Pair" shows the code with a 15-minute countdown |
| **Support sessions** | `POST /platform/tenants/:id/support-sessions {reason, minutes}`, `GET /platform/support-sessions?active_only=true`, `POST /platform/support-sessions/:id/end` | See §11.4 |
| **Admins** (super_admin) | `GET/POST /platform/admins`, `PATCH /platform/admins/:id {version, role, status}` | A new admin gets a `temporary_password` once. The API refuses to remove the last active super admin |
| **Audit** | `GET /platform/audit?tenant_id&admin_user_id&action` | Who, what, tenant, request id, IP, and a details JSON viewer |

### 11.3 Provision wizard

The wizard is a single `POST /platform/tenants`. Collect these fields in 4 short steps, then send them all at once; the call is atomic, so a failure leaves nothing behind:

1. **Business:** `name`, `slug` (lowercase letters, digits and hyphens; checked live), `country_code`, which defaults currency, timezone and VAT (`base_currency`, `timezone` and `vat_rate` can be overridden), and `status` (trial or active).
2. **Plan and modules:** `plan_code`, plus extra `modules[]` (e.g. `fnb` for a restaurant).
3. **Owner:** `email`, `display_name`, and optionally `password`. With no password, a new owner gets a `temporary_password` in the response, **shown once**. An existing user (same email) keeps their password and just gains the tenant.
4. **First store** (optional): `legal_entity {registered_name, tax_id}`, `location {code, name, location_type}` and `terminal {code, name}`.

The response carries every ID: tenant, org root, legal entity, owner, price list, location and terminal. End the wizard with three actions:
- **Open support session** to continue setup;
- **Pair the terminal;**
- **Copy the owner's welcome details.**

**What a new tenant already has:**
- 6 roles (owner, manager, cashier, server, kitchen, stock clerk);
- units of measure, VAT categories and rates, tenders (cash, card, e-wallet, gift card, store credit) and a retail price list;
- reason codes and numbering;
- for PH, the BIR fiscal profile and the SC/PWD discounts.

### 11.4 Support sessions ("act as tenant")

Instead of duplicating every setup screen, the console opens the **Back Office** inside the tenant:

1. The admin enters a reason and a duration (5–480 min, default 60) and calls `POST /platform/tenants/:id/support-sessions`. The response holds `access_token` (a tenant token, no refresh) and `session`.
2. Open the Back Office in a new tab with that token, e.g. via a one-time hand-off page that puts it in memory. Don't put it in the URL.
3. The Back Office works unchanged, with all permissions at the tenant root. Because `GET /auth/me` returns `support_session_id`, the Back Office must:
   - show a persistent banner: **"Support session: <admin> · ends in 42 min · End session"**;
   - hide "switch tenant" and any "remember me".
4. Typical setup in the session: locations, terminals, products and prices, staff (`POST /iam/memberships`), PINs, and pairing codes.
5. **End session** calls `POST /platform/support-sessions/:id/end`. The token stops working immediately; otherwise it expires at `expires_at`. The tenant can see the session, and the audit log records the admin as the actor.

Security rules:
- An admin can't open a support session in a tenant they are a regular member of; they use a normal login there.
- Support memberships never appear in the tenant picker.

### 11.5 Typical onboarding (console + POS)

```
Console: Provision tenant (store + POS-01) → Open support session → Back Office: add products, prices, staff + PINs
       → Terminals → "Pair device" (code ABCD-2345)
POS (Electron, first run): enter ABCD-2345 → POST /devices/pair → stores device key
       → cashier PIN sign-in → open till → sell
Console: End support session · watch "last seen" on Terminals & devices
```

---

## 12. Open questions

1. **Target till hardware:** decided: Electron on Windows (§1.1). Still to confirm: the printer models (USB vs network), the cash drawer connection, whether macOS or Linux tills are needed, and the code-signing certificate.
2. **Card terminal integration:** which provider SDK? This decides the payment sheet's card flow.
3. **PIN length:** the roster sends PIN hashes to paired devices, so a stolen, unlocked device could be used to guess 4-digit PINs offline. Mitigations: a short `valid_until`, encrypted storage, and revoking the device. Decide whether to require 6-digit PINs (the API currently accepts 4–8).
4. **Push updates for the KDS and dashboard:** add an SSE endpoint over the existing outbox?
5. **OpenAPI spec:** generate one from the Go handlers to type the client, instead of maintaining the types by hand.
6. **Vanity tenant domains** (`{slug}.app.com`) vs one login domain with a tenant picker.
7. **MFA for console admins:** `iam.users.mfa_enabled` exists, but TOTP enrolment and verification are not built yet. Add them before the console is exposed on the internet.
