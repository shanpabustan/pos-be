#!/usr/bin/env python3
"""Build (and optionally run) the POS/MMS Postman collection.

    python scripts/postman_collection.py                 # writes docs/postman/*.json
    python scripts/postman_collection.py --run URL [PW]  # also executes it against URL (disposable DB!)

The collection is ordered as a working flow against the demo seed
(seed/01 + seed/02): log in, create data, and reuse returned ids through
collection variables. Every request has a test asserting its expected status.
--run replays the same requests with Python, so the collection is verified
against a live API without Postman/newman.
"""
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request
import uuid

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, "docs", "postman")

# demo seed ids -------------------------------------------------------------
SEED = {
    "tenantId": "aaaaaaaa-0000-7000-8000-000000000001",
    "orgRootId": "10000000-0000-7000-8000-000000000001", "orgRegionNcrId": "10000000-0000-7000-8000-000000000003",
    "orgLeHqId": "10000000-0000-7000-8000-000000000004", "orgWarehouseNodeId": "10000000-0000-7000-8000-000000000006",
    "store001Id": "30000000-0000-7000-8000-000000000001", "warehouseId": "30000000-0000-7000-8000-000000000002",
    "store014Id": "30000000-0000-7000-8000-000000000003",
    "terminal001Id": "40000000-0000-7000-8000-000000000001", "seqSalesInvoice001Id": "41000000-0000-7000-8000-000000000001",
    "cashierMembershipId": "d1000000-0000-7000-8000-000000000002",
    "uomPcsId": "60000000-0000-7000-8000-000000000001", "taxVatableId": "50000000-0000-7000-8000-000000000002",
    "colaId": "90000000-0000-7000-8000-000000000001", "teeRedId": "90000000-0000-7000-8000-000000000002",
    "teeBlueId": "90000000-0000-7000-8000-000000000003", "burgerId": "90000000-0000-7000-8000-000000000004",
    "milkTeaId": "90000000-0000-7000-8000-000000000008", "pearlOptionId": "93000000-0000-7000-8000-000000000003",
    "priceListHqId": "a1000000-0000-7000-8000-000000000001",
    "tenderCashId": "b1000000-0000-7000-8000-000000000001", "tenderUsdId": "b1000000-0000-7000-8000-000000000002",
    "tenderCardId": "b1000000-0000-7000-8000-000000000003",
    "customerMariaId": "b2000000-0000-7000-8000-000000000002",
    "tableT1Id": "b6000000-0000-7000-8000-000000000011", "tableT2Id": "b6000000-0000-7000-8000-000000000012",
    "stationBarId": "b6000000-0000-7000-8000-000000000021",
}

# request spec -----------------------------------------------------------------
# save: {var: "path.in.response"} or {var: ("find", key, value_or_{{var}}, field)}
FOLDERS = []


def folder(name, desc=""):
    FOLDERS.append({"name": name, "description": desc, "items": []})


def req(name, method, path, body=None, expect=200, auth="owner", save=None, headers=None, desc="", form=None):
    FOLDERS[-1]["items"].append(dict(name=name, method=method, path=path, body=body, expect=expect, auth=auth,
                                     save=save or {}, headers=headers or {}, desc=desc, form=form))


# ----------------------------------------------------------------- the flow --
folder("00 Health")
req("Ready (DB ping)", "GET", "/health/ready", auth="none")

folder("01 Auth", "Login returns a user token plus, with tenant_slug (or a single tenant), an access/refresh pair.")
req("Login owner", "POST", "/auth/login", {"email": "{{ownerEmail}}", "password": "{{password}}", "tenant_slug": "demo-group"},
    auth="none", save={"ownerToken": "session.access_token.token", "refreshToken": "session.refresh_token.token",
                       "userToken": "user_token.token"})
req("Login cashier (franchise STORE_014)", "POST", "/auth/login",
    {"email": "{{cashierEmail}}", "password": "{{password}}", "tenant_slug": "demo-group"},
    auth="none", save={"cashierToken": "session.access_token.token"})
req("Me", "GET", "/auth/me")
req("My tenants (user token)", "GET", "/auth/tenants", auth="user")
req("Switch tenant (user token)", "POST", "/auth/switch-tenant", {"tenant_id": "{{tenantId}}"}, auth="user")
req("Refresh token", "POST", "/auth/refresh", {"refresh_token": "{{refreshToken}}"}, auth="none")
req("Wrong password", "POST", "/auth/login", {"email": "{{ownerEmail}}", "password": "nope-nope"}, auth="none", expect=401)

folder("02 Tenant")
req("Tenant profile", "GET", "/tenant")
req("Feature modules", "GET", "/tenant/features")
req("Settings", "GET", "/tenant/settings")
req("Set a setting", "PUT", "/tenant/settings/pos.offline_max_hours", {"value": 72})
req("Get a setting", "GET", "/tenant/settings/pos.offline_max_hours")

folder("03 Org", "Org tree, legal entities, locations, terminals, numbering.")
req("Org tree", "GET", "/org/units")
req("Create org unit (area under NCR)", "POST", "/org/units",
    {"parent_id": "{{orgRegionNcrId}}", "unit_type": "area", "code": "AREA_{{runId}}", "name": "Postman area"},
    expect=201, save={"orgUnitId": "id"})
req("Rename org unit", "PATCH", "/org/units/{{orgUnitId}}", {"version": 1, "name": "Postman area (renamed)"})
req("Legal entities", "GET", "/org/legal-entities")
req("Create location (store under LE_HQ)", "POST", "/org/locations",
    {"parent_id": "{{orgLeHqId}}", "code": "S_{{runId}}", "name": "Postman pop-up", "location_type": "store"},
    expect=201, save={"locationId": "id"})
req("Locations", "GET", "/org/locations?status=active")
req("Location", "GET", "/org/locations/{{locationId}}")
req("Create terminal", "POST", "/org/locations/{{locationId}}/terminals", {"code": "POS-01", "name": "Lane 1"},
    expect=201, save={"terminalId": "id"})
req("Activate terminal", "PATCH", "/org/terminals/{{terminalId}}", {"version": 1, "status": "active"})
req("Terminals at STORE_001", "GET", "/org/locations/{{store001Id}}/terminals")
req("Document sequences", "GET", "/org/document-sequences")
req("Reserve offline receipt block", "POST", "/org/document-sequences/{{seqSalesInvoice001Id}}/blocks",
    {"terminal_id": "{{terminal001Id}}", "size": 100}, expect=201)
req("Sequence blocks of POS-01", "GET", "/org/terminals/{{terminal001Id}}/sequence-blocks")

folder("04 IAM", "Roles, permissions, memberships, role assignments on org subtrees.")
req("Permission catalogue", "GET", "/iam/permissions")
req("Roles", "GET", "/iam/roles")
req("Create role", "POST", "/iam/roles",
    {"code": "SUP_{{runId}}", "name": "Supervisor", "permissions": ["sales.sell", "sales.void"]}, expect=201,
    save={"roleId": "id"})
req("Set role permissions", "PUT", "/iam/roles/{{roleId}}/permissions", {"permissions": ["sales.sell", "sales.void", "sales.refund"]})
req("Memberships", "GET", "/iam/memberships?q=carlo")
req("Assign role to cashier @ NCR", "POST", "/iam/memberships/{{cashierMembershipId}}/roles",
    {"role_id": "{{roleId}}", "org_unit_id": "{{orgRegionNcrId}}"}, expect=201,
    save={"assignmentId": ("find", "role_id", "{{roleId}}", "id")})
req("Revoke role", "DELETE", "/iam/memberships/{{cashierMembershipId}}/roles/{{assignmentId}}", expect=204)

folder("05 Catalog")
req("Units of measure", "GET", "/catalog/uoms")
req("Categories", "GET", "/catalog/categories")
req("Products", "GET", "/catalog/products?q=cola")
req("Create product (with variant + barcode)", "POST", "/catalog/products",
    {"owner_org_unit_id": "{{orgRootId}}", "code": "MUG{{runId}}", "name": "Coffee mug", "base_uom_id": "{{uomPcsId}}",
     "tax_category_id": "{{taxVatableId}}",
     "variants": [{"sku": "MUG{{runId}}", "barcodes": [{"barcode": "99{{runId}}", "barcode_type": "INTERNAL"}]}]},
    expect=201, save={"productId": "id", "productVariantId": "variants.0.id"})
req("Update product (optimistic lock)", "PATCH", "/catalog/products/{{productId}}", {"version": 1, "name": "Coffee mug 350ml"})
req("Stale version -> 409", "PATCH", "/catalog/products/{{productId}}", {"version": 1, "name": "x"}, expect=409)
req("Add variant", "POST", "/catalog/products/{{productId}}/variants", {"sku": "MUG{{runId}}-BLK", "variant_label": "Black"}, expect=201)
req("Product", "GET", "/catalog/products/{{productId}}")
req("POS scan barcode", "GET", "/catalog/scan/4800000000017?location_id={{store001Id}}")
req("Sync feed (variants)", "GET", "/catalog/changes/variants?since=0&limit=50")

folder("06 Pricing")
req("Price lists", "GET", "/pricing/price-lists")
req("Set price (dated row)", "POST", "/pricing/price-lists/{{priceListHqId}}/items",
    {"variant_id": "{{productVariantId}}", "uom_id": "{{uomPcsId}}", "price": "249"}, expect=201)
req("Current price items", "GET", "/pricing/price-lists/{{priceListHqId}}/items?current=true")
req("Resolve price", "GET", "/pricing/resolve?location_id={{store001Id}}&variant_id={{colaId}}&uom_id={{uomPcsId}}&qty=6")
req("Quote a basket", "POST", "/pricing/quote",
    {"location_id": "{{store001Id}}", "lines": [{"barcode": "4800000000017", "qty": "2"},
                                                  {"variant_id": "{{milkTeaId}}", "uom_id": "{{uomPcsId}}", "qty": "1"}]})
req("Discount types", "GET", "/pricing/discount-types", save={"scDiscountId": ("find", "code", "SC", "id")})
req("Active promotions", "GET", "/pricing/promotions?active_only=true")

folder("07 Inventory")
req("Balances at warehouse", "GET", "/inventory/balances?location_id={{warehouseId}}&non_zero=true")
req("Create reason code", "POST", "/inventory/reason-codes", {"code": "FOUND_{{runId}}", "name": "Found", "direction": "in"},
    expect=201, save={"reasonCodeId": "id"})
req("Create + post adjustment", "POST", "/inventory/adjustments",
    {"location_id": "{{warehouseId}}", "reason_code_id": "{{reasonCodeId}}", "post": True,
     "lines": [{"variant_id": "{{teeRedId}}", "qty": "20", "unit_cost": "120"}]}, expect=201, save={"adjustmentId": "id"})
req("Reverse adjustment", "POST", "/inventory/adjustments/{{adjustmentId}}/reverse", {"reason": "entered twice"})
req("Create transfer WH -> STORE_001", "POST", "/inventory/transfers",
    {"source_location_id": "{{warehouseId}}", "dest_location_id": "{{store001Id}}",
     "lines": [{"variant_id": "{{teeRedId}}", "qty_requested": "5"}]},
    expect=201, save={"transferId": "id", "transferLineId": "lines.0.id"})
req("Ship transfer", "POST", "/inventory/transfers/{{transferId}}/ship", {})
req("Receive 3 of 5", "POST", "/inventory/transfers/{{transferId}}/receive",
    {"lines": [{"line_id": "{{transferLineId}}", "qty": "3"}]})
req("Receive the rest", "POST", "/inventory/transfers/{{transferId}}/receive", {})
req("Create spot count", "POST", "/inventory/counts",
    {"location_id": "{{store001Id}}", "count_type": "spot", "variant_ids": ["{{teeRedId}}"]}, expect=201, save={"countId": "id"})
req("Start count (freeze)", "POST", "/inventory/counts/{{countId}}/start", save={"countSystemQty": "lines.0.system_qty"})
req("Enter counted qty", "PUT", "/inventory/counts/{{countId}}/entries",
    {"entries": [{"variant_id": "{{teeRedId}}", "counted_qty": "{{countSystemQty}}"}]})
req("Post count", "POST", "/inventory/counts/{{countId}}/post")
req("Reserve stock", "POST", "/inventory/reservations",
    {"location_id": "{{store001Id}}", "variant_id": "{{teeRedId}}", "qty": "1", "source_doc_type": "ecommerce_order"},
    expect=201, save={"reservationId": "id"})
req("Release reservation", "POST", "/inventory/reservations/{{reservationId}}/release", {})
req("Upsert replenishment rule", "PUT", "/inventory/replenishment-rules",
    {"org_unit_id": "{{orgRegionNcrId}}", "variant_id": "{{teeRedId}}", "reorder_point": "10", "max_qty": "40"})
req("Replenishment status", "GET", "/inventory/replenishment-status?location_id={{warehouseId}}")
req("Movements", "GET", "/inventory/movements?location_id={{warehouseId}}")
req("Lots of cola", "GET", "/inventory/lots?variant_id={{colaId}}")
req("Expiring lots (60 days)", "GET", "/inventory/expiring-lots?days=60")

folder("08 CRM")
req("Customer groups", "GET", "/crm/customer-groups")
req("Create customer", "POST", "/crm/customers", {"name": "Juan Dela Cruz", "phone": "+63917{{runId}}"}, expect=201,
    save={"customerId": "id"})
req("Search customers", "GET", "/crm/customers?q=Juan")
req("Update customer", "PATCH", "/crm/customers/{{customerId}}", {"version": 1, "email": "juan.{{runId}}@example.test"})
req("Anonymize customer (data privacy)", "POST", "/crm/customers/{{customerId}}/anonymize")
req("Create customer with Idempotency-Key", "POST", "/crm/customers", {"name": "Idem {{runId}}"}, expect=201,
    headers={"Idempotency-Key": "pm-{{runId}}-cust"}, desc="Send twice: the second response is replayed (Idempotent-Replayed: true).")
req("...same key again (replayed)", "POST", "/crm/customers", {"name": "Idem {{runId}}"}, expect=201,
    headers={"Idempotency-Key": "pm-{{runId}}-cust"})

folder("09 Sales / POS", "A shift on POS-01: sales (online, SC, USD), void, return, offline sync, readings.")
req("Tender types", "GET", "/sales/tender-types")
req("Tenders at STORE_001", "GET", "/sales/locations/{{store001Id}}/tenders")
req("Open cash session", "POST", "/sales/cash-sessions", {"terminal_id": "{{terminal001Id}}", "opening_float": "1000"},
    expect=201, save={"sessionId": "id"})
req("Post sale (cash)", "POST", "/sales/sales",
    {"client_txn_id": "{{saleTxnId}}", "terminal_id": "{{terminal001Id}}", "customer_id": "{{customerMariaId}}",
     "lines": [{"variant_id": "{{colaId}}", "qty": "2"}], "payments": [{"tender_type_id": "{{tenderCashId}}", "amount": "100"}]},
    expect=201, save={"saleId": "sale_id", "saleBusinessDate": "business_date"})
req("Re-post same client_txn_id (duplicate)", "POST", "/sales/sales",
    {"client_txn_id": "{{saleTxnId}}", "terminal_id": "{{terminal001Id}}",
     "lines": [{"variant_id": "{{colaId}}", "qty": "2"}], "payments": [{"tender_type_id": "{{tenderCashId}}", "amount": "100"}]},
    expect=201, desc="Offline-safe: returns duplicate=true and the original sale_id.")
req("Sale detail", "GET", "/sales/sales/{{saleId}}", save={"saleLineId": "lines.0.id"})
req("SC discount sale (VAT-exempt)", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{terminal001Id}}",
     "lines": [{"variant_id": "{{colaId}}", "qty": "1", "discounts": [{"discount_type_id": "{{scDiscountId}}",
                                                                      "captured": {"id_no": "OSCA-1", "name": "Lola"}}]}],
     "payments": [{"tender_type_id": "{{tenderCashId}}", "amount": "25"}]}, expect=201)
req("USD cash, PHP change", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{terminal001Id}}", "lines": [{"variant_id": "{{colaId}}", "qty": "2"}],
     "payments": [{"tender_type_id": "{{tenderUsdId}}", "amount": "2"}]}, expect=201)
req("Card sale", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{terminal001Id}}", "lines": [{"variant_id": "{{colaId}}", "qty": "1"}],
     "payments": [{"tender_type_id": "{{tenderCardId}}", "amount": "35", "reference": "AUTH123", "card_last4": "4242"}]},
    expect=201, save={"voidSaleId": "sale_id"})
req("Void sale", "POST", "/sales/sales/{{voidSaleId}}/void", {"reason": "wrong item"})
req("Short payment -> 422", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{terminal001Id}}", "lines": [{"variant_id": "{{colaId}}", "qty": "2"}],
     "payments": [{"tender_type_id": "{{tenderCashId}}", "amount": "10"}]}, expect=422)
req("Partial return", "POST", "/sales/returns",
    {"client_txn_id": "{{$guid}}", "original_sale_id": "{{saleId}}", "terminal_id": "{{terminal001Id}}", "reason": "dented can",
     "lines": [{"original_line_id": "{{saleLineId}}", "qty": "1"}],
     "refunds": [{"tender_type_id": "{{tenderCashId}}", "amount": "35"}]}, expect=201, save={"returnId": "return_id"})
req("Return detail", "GET", "/sales/returns/{{returnId}}")
req("Offline sync batch", "POST", "/sales/sync",
    {"terminal_id": "{{terminal001Id}}", "batch_id": "{{$guid}}",
     "sales": [{"client_txn_id": "{{$guid}}", "lines": [{"variant_id": "{{colaId}}", "qty": "1"}],
                "payments": [{"tender_type_id": "{{tenderCardId}}", "amount": "35", "reference": "OFF1"}]}]})
req("Sales at STORE_001", "GET", "/sales/sales?location_id={{store001Id}}")
req("Cash pay-out", "POST", "/sales/cash-sessions/{{sessionId}}/operations", {"type": "pay_out", "amount": "20", "reason": "ice"})
req("X reading", "POST", "/sales/cash-sessions/{{sessionId}}/x-reading", expect=201)
req("Session (expected cash)", "GET", "/sales/cash-sessions/{{sessionId}}", save={"expectedCash": "expected_now"})
req("Close session", "POST", "/sales/cash-sessions/{{sessionId}}/close", {"counted_cash": "{{expectedCash}}"})
req("Z reading", "POST", "/sales/terminals/{{terminal001Id}}/z-reading", {"business_date": "{{saleBusinessDate}}"}, expect=201)
req("Fiscal counters", "GET", "/sales/terminals/{{terminal001Id}}/fiscal-counters")
req("Readings", "GET", "/sales/readings?terminal_id={{terminal001Id}}")

folder("10 Purchasing")
req("Create supplier", "POST", "/purchasing/suppliers",
    {"owner_org_unit_id": "{{orgRootId}}", "code": "SUP{{runId}}", "name": "Postman Supplier", "currency_code": "PHP"},
    expect=201, save={"supplierId": "id"})
req("Supplier cost", "POST", "/purchasing/supplier-items",
    {"supplier_id": "{{supplierId}}", "variant_id": "{{teeBlueId}}", "purchase_uom_id": "{{uomPcsId}}", "cost": "95",
     "currency_code": "PHP", "moq": "6", "pack_multiple": "6", "is_preferred": True}, expect=201)
req("Create PO", "POST", "/purchasing/purchase-orders",
    {"ship_to_location_id": "{{warehouseId}}", "supplier_id": "{{supplierId}}", "currency_code": "PHP",
     "lines": [{"variant_id": "{{teeBlueId}}", "uom_id": "{{uomPcsId}}", "qty_ordered": "12", "unit_cost": "95"}]},
    expect=201, save={"poId": "id", "poLineId": "lines.0.id"})
req("Approve PO", "POST", "/purchasing/purchase-orders/{{poId}}/approve")
req("Receive 5 (posted)", "POST", "/purchasing/goods-receipts",
    {"po_id": "{{poId}}", "location_id": "{{warehouseId}}", "supplier_id": "{{supplierId}}", "currency_code": "PHP",
     "post": True, "lines": [{"po_line_id": "{{poLineId}}", "variant_id": "{{teeBlueId}}", "uom_id": "{{uomPcsId}}",
                               "qty": "5", "unit_cost": "95"}]}, expect=201)
req("PO (partially received)", "GET", "/purchasing/purchase-orders/{{poId}}")
req("Close PO", "POST", "/purchasing/purchase-orders/{{poId}}/close")
req("Supplier return (posted)", "POST", "/purchasing/supplier-returns",
    {"supplier_id": "{{supplierId}}", "location_id": "{{warehouseId}}", "reason": "defective", "post": True,
     "lines": [{"variant_id": "{{teeBlueId}}", "qty": "1"}]}, expect=201)
req("Replenishment rule (WH tee blue)", "PUT", "/inventory/replenishment-rules",
    {"org_unit_id": "{{orgWarehouseNodeId}}", "variant_id": "{{teeBlueId}}", "reorder_point": "1000", "max_qty": "1100",
     "preferred_supplier_id": "{{supplierId}}"})
req("Suggested orders", "POST", "/purchasing/suggested-orders", {"location_id": "{{warehouseId}}"}, expect=201)
req("Purchase orders", "GET", "/purchasing/purchase-orders?supplier_id={{supplierId}}")
req("Inter-company transfer WH -> STORE_014", "POST", "/inventory/transfers",
    {"source_location_id": "{{warehouseId}}", "dest_location_id": "{{store014Id}}",
     "lines": [{"variant_id": "{{teeBlueId}}", "qty_requested": "2"}]}, expect=201, save={"icTransferId": "id"})
req("Ship it (creates IC docs)", "POST", "/inventory/transfers/{{icTransferId}}/ship", {})
req("Inter-company documents", "GET", "/purchasing/intercompany-documents?transfer_id={{icTransferId}}")
req("Franchise royalty basis", "GET", "/purchasing/franchise-sales-basis")

folder("11 Loyalty & stored value")
req("Loyalty programs", "GET", "/loyalty/programs")
req("Maria's loyalty account", "GET", "/loyalty/accounts?customer_id={{customerMariaId}}", save={"loyaltyAccountId": "0.id"})
req("Adjust points", "POST", "/loyalty/accounts/{{loyaltyAccountId}}/adjust", {"points": "50", "notes": "welcome bonus"})
req("Loyalty account + ledger", "GET", "/loyalty/accounts/{{loyaltyAccountId}}")
req("Run point expiry", "POST", "/loyalty/expire", {})
req("Issue gift card", "POST", "/stored-value/accounts", {"kind": "gift_card", "currency_code": "PHP", "amount": "500"},
    expect=201, save={"giftCardId": "id", "giftCardNo": "account_no"})
req("Look up card by number", "GET", "/stored-value/accounts?account_no={{giftCardNo}}")
req("Load card", "POST", "/stored-value/accounts/{{giftCardId}}/load", {"amount": "100"})
req("Card + ledger", "GET", "/stored-value/accounts/{{giftCardId}}")

folder("12 Integration", "Webhooks, external ids, CSV imports (files under docs/postman/samples).")
req("Create webhook (secret shown once)", "POST", "/integration/webhooks",
    {"name": "erp", "url": "https://example.test/hooks/pos", "event_types": ["sale.*", "purchasing.received"]},
    expect=201, save={"webhookId": "id"})
req("Webhooks", "GET", "/integration/webhooks")
req("Rotate secret", "POST", "/integration/webhooks/{{webhookId}}/rotate-secret", save={"webhookVersion": "version"})
req("Pause webhook", "PATCH", "/integration/webhooks/{{webhookId}}", {"version": "#{{webhookVersion}}", "status": "paused"})
req("Deliveries", "GET", "/integration/webhooks/{{webhookId}}/deliveries")
req("Delete webhook", "DELETE", "/integration/webhooks/{{webhookId}}")
req("Map external id", "PUT", "/integration/external-refs",
    {"system": "shopify", "entity_type": "variant", "entity_id": "{{colaId}}", "external_id": "gid://shopify/ProductVariant/{{runId}}"},
    save={"externalRefId": "id"})
req("Find external id", "GET", "/integration/external-refs?system=shopify&entity_type=variant&entity_id={{colaId}}")
req("Delete external id", "DELETE", "/integration/external-refs/{{externalRefId}}")
req("Import products (CSV)", "POST", "/integration/imports", expect=201, save={"importJobId": "id"},
    form={"type": "products", "file": "samples/products.csv"})
req("Import prices (CSV)", "POST", "/integration/imports", expect=201, form={"type": "prices", "file": "samples/prices.csv"})
req("Import opening stock (CSV)", "POST", "/integration/imports", expect=201,
    form={"type": "opening_stock", "file": "samples/opening_stock.csv"})
req("Import job + errors", "GET", "/integration/imports/{{importJobId}}")
req("Import jobs", "GET", "/integration/imports")

folder("13 Audit & reports")
req("Audit log (price changes)", "GET", "/audit/logs?entity_type=pricing.price_list_items")
req("Business events", "GET", "/audit/business-events")
req("Refresh reports", "POST", "/reports/refresh", {"from": "{{yesterday}}", "to": "{{today}}"})
req("Daily sales by variant", "GET", "/reports/daily-sales?group_by=variant")
req("Daily tenders", "GET", "/reports/daily-tenders")
req("Stock snapshot", "GET", "/reports/stock-snapshot")

folder("14 F&B", "Table service at STORE_001: tab -> fire -> kitchen display -> pay.")
req("Open shift for the tab", "POST", "/sales/cash-sessions", {"terminal_id": "{{terminal001Id}}"}, expect=201,
    save={"fnbSessionId": "id"})
req("Floor tables", "GET", "/fnb/tables?location_id={{store001Id}}")
req("Kitchen stations", "GET", "/fnb/stations?location_id={{store001Id}}")
req("Open tab on T1", "POST", "/fnb/orders", {"table_id": "{{tableT1Id}}", "covers": 2, "terminal_id": "{{terminal001Id}}"},
    expect=201, save={"fnbOrderId": "id"})
req("Add items", "POST", "/fnb/orders/{{fnbOrderId}}/items",
    {"items": [{"variant_id": "{{milkTeaId}}", "qty": "2", "modifiers": [{"modifier_option_id": "{{pearlOptionId}}"}]},
               {"variant_id": "{{burgerId}}", "qty": "1", "course": 2}]})
req("Fire to kitchen", "POST", "/fnb/orders/{{fnbOrderId}}/fire", {})
req("Bar display", "GET", "/fnb/kitchen-tickets?station_id={{stationBarId}}", save={"ticketId": "0.id"})
req("Bump ticket", "POST", "/fnb/kitchen-tickets/{{ticketId}}/status", {"status": "bumped"})
req("Tab", "GET", "/fnb/orders/{{fnbOrderId}}")
req("Pay the tab (posts a sale)", "POST", "/fnb/orders/{{fnbOrderId}}/close",
    {"client_txn_id": "{{$guid}}", "payments": [{"tender_type_id": "{{tenderCashId}}", "amount": "400"}]})
req("Table ready again", "PATCH", "/fnb/tables/{{tableT1Id}}/status", {"status": "available"})
req("Book table T2", "POST", "/fnb/reservations",
    {"location_id": "{{store001Id}}", "table_id": "{{tableT2Id}}", "guest_name": "Reyes", "party_size": 2,
     "reserved_for": "{{tomorrow}}T11:00:00Z"}, expect=201, save={"fnbReservationId": "id"})
req("Reservations tomorrow", "GET", "/fnb/reservations?location_id={{store001Id}}&date={{tomorrow}}")
req("Cancel booking", "PATCH", "/fnb/reservations/{{fnbReservationId}}/status", {"version": 1, "status": "cancelled"})
req("Close the shift", "GET", "/sales/cash-sessions/{{fnbSessionId}}", save={"fnbExpectedCash": "expected_now"})
req("...close it", "POST", "/sales/cash-sessions/{{fnbSessionId}}/close", {"counted_cash": "{{fnbExpectedCash}}"})

folder("15 Access control", "The franchise cashier (STORE_014 scope, cashier role) is refused elsewhere.")
req("Cashier: sell at STORE_001 -> 403", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{terminal001Id}}", "lines": [{"variant_id": "{{colaId}}", "qty": "1"}],
     "payments": [{"tender_type_id": "{{tenderCashId}}", "amount": "35"}]}, auth="cashier", expect=403)
req("Cashier: manage roles -> 403", "GET", "/iam/roles", auth="cashier", expect=403)
req("Cashier: audit -> 403", "GET", "/audit/logs", auth="cashier", expect=403)
req("Cashier: own locations only", "GET", "/org/locations", auth="cashier")
req("No token -> 401", "GET", "/catalog/products", auth="none", expect=401)

folder("16 Utility (dev only)", "Mounted only with ENABLE_UTILITY_ROUTES=true.")
req("Hash a password (for seed users)", "POST", "/utility/hash-password", {"password": "Passw0rd!"}, auth="none")

folder("17 Platform console (super admin)",
       "Super admin console: provision a tenant, open a support session to set it up through the normal API, "
       "add staff + PIN, issue a POS pairing code, end the session. Uses platform tokens (admin@platform.test).")
req("Console login", "POST", "/platform/auth/login", {"email": "{{platformAdminEmail}}", "password": "{{password}}"},
    auth="none", save={"platformToken": "access_token.token", "platformRefresh": "refresh_token.token"})
req("Console refresh", "POST", "/platform/auth/refresh", {"refresh_token": "{{platformRefresh}}"}, auth="none")
req("Console me", "GET", "/platform/auth/me", auth="platform")
req("Tenant token on the console -> 401", "GET", "/platform/tenants", auth="owner", expect=401)
req("Platform token on a tenant route -> 401", "GET", "/catalog/products", auth="platform", expect=401)
req("Overview", "GET", "/platform/overview", auth="platform")
req("Plans", "GET", "/platform/plans", auth="platform")
req("Create plan", "POST", "/platform/plans",
    {"code": "pm_{{runSlug}}", "name": "Postman plan", "price": "999", "billing_period": "monthly", "trial_days": 14,
     "grace_days": 5, "limits": {"max_locations": 2, "max_terminals": 4}, "included_modules": ["retail_core", "loyalty"]},
    auth="platform", expect=201, save={"pmPlanId": ("find", "code", "pm_{{runSlug}}", "id")})
req("Edit plan (price, limits)", "PATCH", "/platform/plans/{{pmPlanId}}",
    {"version": 1, "price": "1199", "limits": {"max_locations": 3, "max_terminals": 6}, "description": "Edited by Postman"},
    auth="platform")
req("Unknown limit key -> 422", "PATCH", "/platform/plans/{{pmPlanId}}", {"version": 2, "limits": {"max_cats": 1}},
    auth="platform", expect=422)
req("Retire the plan", "PATCH", "/platform/plans/{{pmPlanId}}", {"version": 2, "is_active": False}, auth="platform")
req("Tenants", "GET", "/platform/tenants?q=demo", auth="platform")
req("Provision tenant (store + terminal)", "POST", "/platform/tenants",
    {"slug": "pm-{{runSlug}}", "name": "Postman Cafe {{runId}}", "country_code": "PH", "status": "trial",
     "plan_code": "starter", "modules": ["fnb"],
     "owner": {"email": "owner.{{runSlug}}@example.test", "display_name": "Postman Owner", "password": "Passw0rd!123"},
     "legal_entity": {"registered_name": "Postman Cafe Inc", "tax_id": "000-123-456-000"},
     "location": {"code": "MAIN", "name": "Main branch"}, "terminal": {"code": "POS-01", "name": "Counter"}},
    auth="platform", expect=201,
    save={"newTenantId": "tenant_id", "newOrgRootId": "org_root_id", "newLocationId": "location_id",
          "newTerminalId": "terminal_id", "newPriceListId": "price_list_id"})
req("Same slug again -> 422", "POST", "/platform/tenants",
    {"slug": "pm-{{runSlug}}", "name": "Dup", "country_code": "PH", "owner": {"email": "dup.{{runSlug}}@example.test"}},
    auth="platform", expect=422)
req("Tenant detail", "GET", "/platform/tenants/{{newTenantId}}", auth="platform")
req("Module outside the plan -> 422", "PUT", "/platform/tenants/{{newTenantId}}/features",
    {"modules": [{"code": "lot_tracking", "enabled": True}]}, auth="platform", expect=422,
    desc="Starter includes loyalty + BIR; fnb was requested at provisioning, so it became an add-on.")
req("Deal: add-on lot_tracking, max 2 terminals", "PUT", "/platform/tenants/{{newTenantId}}/subscription/limits",
    {"addon_modules": ["fnb", "lot_tracking"], "limit_overrides": {"max_terminals": 2}, "notes": "Launch deal"},
    auth="platform")
req("Toggle modules", "PUT", "/platform/tenants/{{newTenantId}}/features",
    {"modules": [{"code": "loyalty", "enabled": True}, {"code": "lot_tracking", "enabled": True}]}, auth="platform")
req("Core module cannot be turned off -> 422", "PUT", "/platform/tenants/{{newTenantId}}/features",
    {"modules": [{"code": "retail_core", "enabled": False}]}, auth="platform", expect=422)
req("Activate tenant", "PATCH", "/platform/tenants/{{newTenantId}}", {"version": 1, "status": "active"}, auth="platform")
req("Move to growth plan", "PUT", "/platform/tenants/{{newTenantId}}/subscription",
    {"plan_code": "growth", "apply_modules": True}, auth="platform")
req("Retired plan cannot be chosen -> 422", "PUT", "/platform/tenants/{{newTenantId}}/subscription",
    {"plan_code": "pm_{{runSlug}}"}, auth="platform", expect=422)
req("Subscription (current, history, events, payments)", "GET", "/platform/tenants/{{newTenantId}}/subscription",
    auth="platform")
req("Record a payment (manual billing)", "POST", "/platform/tenants/{{newTenantId}}/payments",
    {"amount": "4999", "periods": 1, "method": "bank_transfer", "reference": "BDO-{{runId}}"}, auth="platform", expect=201)
req("Payments", "GET", "/platform/tenants/{{newTenantId}}/payments", auth="platform")
req("Extend the period (goodwill)", "POST", "/platform/tenants/{{newTenantId}}/subscription/extend",
    {"until": "2030-01-01T00:00:00Z", "reason": "Launch promo"}, auth="platform")
req("Schedule cancellation at period end", "POST", "/platform/tenants/{{newTenantId}}/subscription/cancel",
    {"at_period_end": True, "reason": "Owner asked to stop renewing"}, auth="platform")
req("...changed their mind: reactivate", "POST", "/platform/tenants/{{newTenantId}}/subscription/reactivate", {},
    auth="platform")
req("Usage vs limits", "GET", "/platform/tenants/{{newTenantId}}/usage", auth="platform")
req("Settings catalog", "GET", "/platform/settings/catalog", auth="platform")
req("Tenant settings", "GET", "/platform/tenants/{{newTenantId}}/settings", auth="platform")
req("Set offline hours", "PUT", "/platform/tenants/{{newTenantId}}/settings/pos.offline_max_hours", {"value": 48},
    auth="platform")
req("Out-of-range setting -> 422", "PUT", "/platform/tenants/{{newTenantId}}/settings/pos.offline_max_hours",
    {"value": 9999}, auth="platform", expect=422)
req("Wrong type -> 422", "PUT", "/platform/tenants/{{newTenantId}}/settings/pos.offline_pin_login", {"value": "yes"},
    auth="platform", expect=422)
req("Reset a setting to default", "DELETE", "/platform/tenants/{{newTenantId}}/settings/pos.receipt_block_size",
    auth="platform")
req("Subscriptions renewing within 30 days", "GET", "/platform/subscriptions?status=live&ending_within_days=30",
    auth="platform")
req("Dashboard", "GET", "/platform/overview", auth="platform")
req("Open support session", "POST", "/platform/tenants/{{newTenantId}}/support-sessions",
    {"reason": "Onboarding: stores, staff and POS", "minutes": 30}, auth="platform", expect=201,
    save={"supportToken": "access_token.token", "supportSessionId": "session.id"})
req("Support: /auth/me shows the session", "GET", "/auth/me", auth="support")
req("Support: roles", "GET", "/iam/roles", auth="support", save={"newCashierRoleId": ("find", "code", "cashier", "id")})
req("Support: add a cashier", "POST", "/iam/memberships",
    {"email": "cashier.{{runSlug}}@example.test", "display_name": "Postman Cashier", "employee_code": "C001",
     "default_location_id": "{{newLocationId}}", "roles": [{"role_id": "{{newCashierRoleId}}", "org_unit_id": "{{newOrgRootId}}"}]},
    auth="support", expect=201, save={"newCashierMembershipId": "id"},
    desc="A new email creates the user; the temporary password is returned once.")
req("Support: weak PIN -> 422", "PUT", "/iam/memberships/{{newCashierMembershipId}}/pin", {"pin": "1234"},
    auth="support", expect=422)
req("Support: set cashier PIN", "PUT", "/iam/memberships/{{newCashierMembershipId}}/pin", {"pin": "4826"}, auth="support")
req("Support: second terminal (numbering auto-created)", "POST", "/org/locations/{{newLocationId}}/terminals",
    {"code": "POS-02", "name": "Drive-thru"}, auth="support", expect=201)
req("Support: third terminal over the deal's limit -> 422", "POST", "/org/locations/{{newLocationId}}/terminals",
    {"code": "POS-03", "name": "Extra"}, auth="support", expect=422,
    desc="max_terminals 2 (per-tenant override) carried over to the growth subscription.")
req("Support: pairing code for POS-01", "POST", "/org/terminals/{{newTerminalId}}/pairing-code", auth="support",
    expect=201, save={"pairingCode": "code"})
req("Console: tenant terminals", "GET", "/platform/tenants/{{newTenantId}}/terminals", auth="platform")
req("Console: active support sessions", "GET", "/platform/support-sessions?active_only=true", auth="platform")
req("Console: end support session", "POST", "/platform/support-sessions/{{supportSessionId}}/end", auth="platform")
req("Support token after end -> 401", "GET", "/org/locations", auth="support", expect=401)
req("Console: tenant audit trail", "GET", "/platform/audit?tenant_id={{newTenantId}}", auth="platform")
req("Console: admins", "GET", "/platform/admins", auth="platform")

folder("18 POS device", "Electron POS: pair with the code, boot from /devices/me, cashier PIN sign-in, then normal API "
       "calls with the cashier's token + X-Terminal-ID. Device calls send X-Device-Key.")
req("Pair with a wrong code -> 400", "POST", "/devices/pair", {"code": "AAAA-BBBB", "device_name": "x"}, auth="none", expect=400)
req("Pair device", "POST", "/devices/pair",
    {"code": "{{pairingCode}}", "device_name": "Counter PC", "app_version": "1.0.0", "fingerprint": "pm-{{runId}}"},
    auth="none", expect=201, save={"deviceKey": "device_key", "deviceId": "device_id"},
    desc="The device key is returned once; the Electron app stores it with safeStorage.")
req("Reuse the code -> 400", "POST", "/devices/pair", {"code": "{{pairingCode}}", "device_name": "again"}, auth="none", expect=400)
req("Device boot context", "GET", "/devices/me", auth="device")
req("Wrong PIN -> 401", "POST", "/devices/login", {"employee_code": "C001", "pin": "9999"}, auth="device", expect=401)
req("Cashier PIN sign-in", "POST", "/devices/login", {"employee_code": "C001", "pin": "4826"}, auth="device",
    save={"deviceCashierToken": "access_token.token"})
req("Owner password sign-in", "POST", "/devices/login",
    {"email": "owner.{{runSlug}}@example.test", "password": "Passw0rd!123"}, auth="device",
    save={"deviceOwnerToken": "access_token.token"})
# --- owner sets up a product, its price and the site's products (closed assortment)
req("Owner: tax categories", "GET", "/catalog/tax-categories", auth="devowner",
    save={"newTaxVatId": ("find", "code", "VATABLE", "id")})
req("Owner: units of measure", "GET", "/catalog/uoms", auth="devowner", save={"newUomPcsId": ("find", "code", "PCS", "id")})
req("Owner: create product", "POST", "/catalog/products",
    {"owner_org_unit_id": "{{newOrgRootId}}", "code": "LATTE", "name": "Cafe latte", "base_uom_id": "{{newUomPcsId}}",
     "tax_category_id": "{{newTaxVatId}}",
     "variants": [{"sku": "LATTE", "barcodes": [{"barcode": "77{{runId}}", "barcode_type": "INTERNAL"}]}]},
    auth="devowner", expect=201, save={"newVariantId": "variants.0.id"})
req("Owner: price it", "POST", "/pricing/price-lists/{{newPriceListId}}/items",
    {"variant_id": "{{newVariantId}}", "uom_id": "{{newUomPcsId}}", "price": "120"}, auth="devowner", expect=201)
req("Owner: closed assortment (only ranged products sell)", "PUT", "/tenant/settings/catalog.ranged_by_default",
    {"value": False}, auth="devowner")
req("Owner: site products (nothing available yet)", "GET", "/catalog/locations/{{newLocationId}}/products?available_only=true",
    auth="devowner")
req("Cashier: tenders at the site", "GET", "/sales/locations/{{newLocationId}}/tenders", auth="devcashier",
    save={"newCashTenderId": ("find", "code", "CASH", "id")})
req("Cashier opens the till", "POST", "/sales/cash-sessions", {"terminal_id": "{{newTerminalId}}", "opening_float": "500"},
    auth="devcashier", expect=201, headers={"X-Terminal-ID": "{{newTerminalId}}"}, save={"newSessionId": "id"})
req("Sale of an unranged product -> 422", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{newTerminalId}}", "lines": [{"variant_id": "{{newVariantId}}", "qty": "1"}],
     "payments": [{"tender_type_id": "{{newCashTenderId}}", "amount": "120"}]},
    auth="devcashier", expect=422, headers={"X-Terminal-ID": "{{newTerminalId}}"})
req("Owner: range the product at the site", "PUT", "/catalog/assortments",
    {"location_id": "{{newLocationId}}", "items": [{"variant_id": "{{newVariantId}}", "is_ranged": True, "is_sellable": True}]},
    auth="devowner")
req("Owner: site products (available)", "GET", "/catalog/locations/{{newLocationId}}/products?available_only=true",
    auth="devowner")
req("Owner: site overrides", "GET", "/catalog/assortments?location_id={{newLocationId}}", auth="devowner",
    save={"newAssortmentId": "0.id"})
req("POS: availability feed", "GET", "/catalog/changes/availability?location_id={{newLocationId}}&since=0",
    auth="devcashier")
req("Cashier sells online", "POST", "/sales/sales",
    {"client_txn_id": "{{$guid}}", "terminal_id": "{{newTerminalId}}", "lines": [{"variant_id": "{{newVariantId}}", "qty": "1"}],
     "payments": [{"tender_type_id": "{{newCashTenderId}}", "amount": "200"}]},
    auth="devcashier", expect=201, headers={"X-Terminal-ID": "{{newTerminalId}}"})
# --- offline: roster for PIN sign-in, then a device-authenticated upload
req("Offline roster (PIN hashes)", "GET", "/devices/roster", auth="device",
    desc="Staff allowed at this site with a PIN; verify PINs locally (argon2id) until valid_until.")
req("Offline sync without cashier -> 422", "POST", "/devices/sync",
    {"batch_id": "{{$guid}}", "sales": [{"client_txn_id": "{{$guid}}", "lines": [{"variant_id": "{{newVariantId}}", "qty": "1"}],
                                         "payments": [{"tender_type_id": "{{newCashTenderId}}", "amount": "120"}]}]},
    auth="device", expect=422)
req("Offline sync (sale rung up offline)", "POST", "/devices/sync",
    {"batch_id": "{{$guid}}", "sales": [{"client_txn_id": "{{$guid}}", "cashier_membership_id": "{{newCashierMembershipId}}",
                                         "captured_at": "{{today}}T09:30:00Z",
                                         "lines": [{"variant_id": "{{newVariantId}}", "qty": "2"}],
                                         "payments": [{"tender_type_id": "{{newCashTenderId}}", "amount": "240"}]}]},
    auth="device")
req("Cashier: till expected cash", "GET", "/sales/cash-sessions/{{newSessionId}}", auth="devcashier",
    save={"newExpectedCash": "expected_now"})
req("Cashier closes the till", "POST", "/sales/cash-sessions/{{newSessionId}}/close", {"counted_cash": "{{newExpectedCash}}"},
    auth="devcashier", headers={"X-Terminal-ID": "{{newTerminalId}}"})
req("Owner: reset the site override", "DELETE", "/catalog/assortments/{{newAssortmentId}}", auth="devowner")
req("Console: unpair device", "POST", "/platform/tenants/{{newTenantId}}/devices/{{deviceId}}/revoke", auth="platform")
req("Unpaired device -> 401", "GET", "/devices/me", auth="device", expect=401)

# ------------------------------------------------------------ Postman JSON --
AUTH_VAR = {"owner": "ownerToken", "cashier": "cashierToken", "user": "userToken", "platform": "platformToken",
            "support": "supportToken", "devcashier": "deviceCashierToken", "devowner": "deviceOwnerToken"}

LOGIN_PRE = """// one id per run (unique codes), and dates for reports / reservations
if (!pm.collectionVariables.get('runId')) {
  pm.collectionVariables.set('runId', Date.now().toString(36).toUpperCase().slice(-6));
}
pm.collectionVariables.set('runSlug', pm.collectionVariables.get('runId').toLowerCase());
if (!pm.collectionVariables.get('saleTxnId')) {
  pm.collectionVariables.set('saleTxnId', pm.variables.replaceIn('{{$guid}}'));
}
const d = n => new Date(Date.now() + n * 864e5).toISOString().slice(0, 10);
pm.collectionVariables.set('today', d(0));
pm.collectionVariables.set('yesterday', d(-1));
pm.collectionVariables.set('tomorrow', d(1));"""


def raw_json(body, indent=None):
    """JSON text; a "#{{var}}" string becomes a bare {{var}} (numbers from variables)."""
    return re.sub(r'"#(\{\{\w+\}\})"', r"\1", json.dumps(body, indent=indent))


def js_path(path):
    parts = "".join(f"[{p}]" if p.isdigit() else f"[{json.dumps(p)}]" for p in path.split("."))
    return f"body.response{parts}"


def test_script(it):
    lines = [f"pm.test('status {it['expect']}', () => pm.response.to.have.status({it['expect']}));"]
    if it["save"]:
        lines.append("let body = {}; try { body = pm.response.json(); } catch (e) {}")
        for var, spec in it["save"].items():
            if isinstance(spec, tuple):
                _, key, value, field = spec
                v = f"pm.collectionVariables.get('{value[2:-2]}')" if value.startswith("{{") else json.dumps(value)
                expr = f"((body.response || []).find(x => x[{json.dumps(key)}] === {v}) || {{}})[{json.dumps(field)}]"
            else:
                expr = js_path(spec)
            lines.append(f"try {{ const v = {expr}; if (v !== undefined && v !== null) "
                         f"pm.collectionVariables.set('{var}', typeof v === 'object' ? JSON.stringify(v) : String(v)); }} catch (e) {{}}")
    return lines


def postman_item(it):
    url = "{{baseUrl}}/api/v1" + it["path"]
    path_part, _, query = it["path"].partition("?")
    r = {
        "method": it["method"],
        "header": [{"key": k, "value": v} for k, v in it["headers"].items()],
        "url": {"raw": url, "host": ["{{baseUrl}}"], "path": ["api", "v1"] + [p for p in path_part.strip("/").split("/") if p]},
        "description": it["desc"],
    }
    if query:
        r["url"]["query"] = [dict(zip(("key", "value"), (kv.split("=", 1) + [""])[:2])) for kv in query.split("&")]
    if it["auth"] == "none":
        r["auth"] = {"type": "noauth"}
    elif it["auth"] == "device":
        r["auth"] = {"type": "noauth"}
        r["header"].append({"key": "X-Device-Key", "value": "{{deviceKey}}"})
    elif it["auth"] != "owner":
        r["auth"] = {"type": "bearer", "bearer": [{"key": "token", "value": "{{" + AUTH_VAR[it["auth"]] + "}}", "type": "string"}]}
    if it["form"]:
        r["body"] = {"mode": "formdata", "formdata": [
            {"key": "type", "value": it["form"]["type"], "type": "text"},
            {"key": "file", "type": "file", "src": it["form"]["file"]}]}
    elif it["body"] is not None:
        r["header"].append({"key": "Content-Type", "value": "application/json"})
        r["body"] = {"mode": "raw", "raw": raw_json(it["body"], indent=2), "options": {"raw": {"language": "json"}}}
    events = [{"listen": "test", "script": {"type": "text/javascript", "exec": test_script(it)}}]
    return {"name": it["name"], "event": events, "request": r}


def build():
    variables = {"baseUrl": "http://localhost:8000", "ownerEmail": "owner@demo.test", "cashierEmail": "cashier@xyz.test",
                 "platformAdminEmail": "admin@platform.test", "password": "Passw0rd!", **SEED}
    collection = {
        "info": {
            "_postman_id": "6f0c2b1e-5c1a-4d7e-9f3a-pos-mms-api".replace("pos-mms-api", "000000000001"),
            "name": "POS / MMS API",
            "description": ("Multi-tenant POS + MMS API (Phases 0-8). Run top to bottom against a database loaded with "
                            "seed/01 + 02 + 03 (seed users' password set). Login stores tokens and ids in collection "
                            "variables; each request asserts its expected status. Generated by scripts/postman_collection.py."),
            "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
        },
        "auth": {"type": "bearer", "bearer": [{"key": "token", "value": "{{ownerToken}}", "type": "string"}]},
        # runs before every request (guarded), so any folder can be run on its own
        "event": [{"listen": "prerequest", "script": {"type": "text/javascript", "exec": LOGIN_PRE.split(chr(10))}}],
        "variable": [{"key": k, "value": v} for k, v in variables.items()],
        "item": [{"name": f["name"], "description": f["description"], "item": [postman_item(i) for i in f["items"]]}
                 for f in FOLDERS],
    }
    env = {
        "id": "0b6a8c1e-0000-4000-8000-000000000001", "name": "POS/MMS local",
        "values": [{"key": "baseUrl", "value": "http://localhost:8000", "enabled": True},
                   {"key": "password", "value": "Passw0rd!", "enabled": True, "type": "secret"}],
        "_postman_variable_scope": "environment",
    }
    os.makedirs(os.path.join(OUT, "samples"), exist_ok=True)
    with open(os.path.join(OUT, "pos-mms.postman_collection.json"), "w", encoding="utf-8") as f:
        json.dump(collection, f, indent=2)
    with open(os.path.join(OUT, "pos-mms-local.postman_environment.json"), "w", encoding="utf-8") as f:
        json.dump(env, f, indent=2)
    samples = {
        "products.csv": "code,name,sku,barcode,base_uom_code,tax_category_code,category_code\n"
                        "PMIMP1,Imported water 500ml,PMIMP1,4800000999011,PCS,VATABLE,BEV_SOFT\n"
                        "PMIMP2,Bad row (unknown tax),PMIMP2,,PCS,NO_SUCH_TAX,\n",
        "prices.csv": "price_list_code,sku,uom_code,price,min_qty\nHQ_RETAIL,PMIMP1,PCS,20.00,1\n",
        "opening_stock.csv": "location_code,sku,qty,unit_cost,lot_no,expiry_date\nSTORE_001,PMIMP1,48,9.50,,\n",
    }
    for name, text in samples.items():
        with open(os.path.join(OUT, "samples", name), "w", encoding="utf-8", newline="") as f:
            f.write(text)
    n = sum(len(f["items"]) for f in FOLDERS)
    print(f"wrote {n} requests in {len(FOLDERS)} folders to {os.path.relpath(OUT, ROOT)}")
    return n


# -------------------------------------------------------------- runner --
def run(base, password):
    """Replays the collection with the same variables and tests (verification)."""
    import datetime
    v = {"baseUrl": base.rstrip("/"), "password": password, "ownerEmail": "owner@demo.test",
         "cashierEmail": "cashier@xyz.test", **SEED,
         "runId": uuid.uuid4().hex[:6].upper(), "saleTxnId": str(uuid.uuid4()),
         "platformAdminEmail": "admin@platform.test"}
    v["runSlug"] = v["runId"].lower()
    today = datetime.date.today()
    v.update(today=str(today), yesterday=str(today - datetime.timedelta(days=1)), tomorrow=str(today + datetime.timedelta(days=1)))

    def sub(text):
        text = re.sub(r"\{\{\$guid\}\}", lambda _: str(uuid.uuid4()), text)
        return re.sub(r"\{\{(\w+)\}\}", lambda m: str(v.get(m.group(1), m.group(0))), text)

    def dig(obj, path):
        for p in path.split("."):
            obj = obj[int(p)] if p.isdigit() else obj[p]
        return obj

    ok = bad = 0
    for f in FOLDERS:
        for it in f["items"]:
            url = sub(v["baseUrl"] + "/api/v1" + it["path"])
            headers = {k: sub(h) for k, h in it["headers"].items()}
            data = None
            if it["form"]:
                boundary = "pm" + uuid.uuid4().hex
                content = open(os.path.join(OUT, it["form"]["file"]), encoding="utf-8").read()
                data = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"type\"\r\n\r\n{it['form']['type']}\r\n"
                        f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"x.csv\"\r\n\r\n"
                        f"{content}\r\n--{boundary}--\r\n").encode()
                headers["Content-Type"] = f"multipart/form-data; boundary={boundary}"
            elif it["body"] is not None:
                data = sub(raw_json(it["body"])).encode()
                headers["Content-Type"] = "application/json"
            if it["auth"] == "device":
                headers["X-Device-Key"] = str(v.get("deviceKey", ""))
            elif it["auth"] in AUTH_VAR or it["auth"] == "owner":
                headers["Authorization"] = "Bearer " + str(v.get(AUTH_VAR.get(it["auth"], "ownerToken"), ""))
            t0 = time.time()
            rq = urllib.request.Request(url, data=data, method=it["method"], headers=headers)
            try:
                with urllib.request.urlopen(rq, timeout=60) as r:
                    status, raw = r.status, r.read()
            except urllib.error.HTTPError as e:
                status, raw = e.code, e.read()
            try:
                body = json.loads(raw) if raw else {}
            except ValueError:
                body = {}
            if time.time() - t0 > 5:
                print(f"SLOW  {it['name']}: {time.time() - t0:.1f}s", flush=True)
            if status == it["expect"]:
                ok += 1
            else:
                bad += 1
                print(f"FAIL  {f['name']} / {it['name']}: {status} (want {it['expect']}) {body.get('message', '')} {body.get('error', '')}")
            for var, spec in it["save"].items():
                try:
                    resp = body.get("response")
                    if isinstance(spec, tuple):
                        _, key, value, field = spec
                        value = sub(value)
                        val = next(x[field] for x in resp if str(x[key]) == value)
                    else:
                        val = dig(resp, spec)
                    v[var] = val
                except (KeyError, IndexError, TypeError, StopIteration):
                    pass
    print(f"== {ok} passed, {bad} failed")
    return bad


if __name__ == "__main__":
    build()
    if "--run" in sys.argv:
        i = sys.argv.index("--run")
        url = sys.argv[i + 1]
        pw = sys.argv[i + 2] if len(sys.argv) > i + 2 else "Passw0rd!"
        sys.exit(1 if run(url, pw) else 0)
