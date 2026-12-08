#!/usr/bin/env python3
"""End-to-end API smoke test against a DISPOSABLE database with the demo seed.

It logs in as the seed users and exercises every module (it creates data).
Usage:  python scripts/smoke_test.py [base_url] [password]
        (defaults: http://localhost:8000, Passw0rd!)
Set the seed users' password first (POST /api/v1/utility/hash-password, then
UPDATE iam.users SET password_hash = ... as app_platform).
"""
import json
import sys
import urllib.error
import urllib.request
import uuid

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8000").rstrip("/") + "/api/v1"
PASSWORD = sys.argv[2] if len(sys.argv) > 2 else "Passw0rd!"

# demo seed ids
TENANT = "aaaaaaaa-0000-7000-8000-000000000001"
ROOT, NCR, LE_HQ = "10000000-0000-7000-8000-000000000001", "10000000-0000-7000-8000-000000000003", "10000000-0000-7000-8000-000000000004"
S001, WH, S014 = "30000000-0000-7000-8000-000000000001", "30000000-0000-7000-8000-000000000002", "30000000-0000-7000-8000-000000000003"
TERM_S001 = "40000000-0000-7000-8000-000000000001"
COLA, TEE_RED, TEE_BLU = "90000000-0000-7000-8000-000000000001", "90000000-0000-7000-8000-000000000002", "90000000-0000-7000-8000-000000000003"
BURGER, COMBO, MILKTEA = "90000000-0000-7000-8000-000000000004", "90000000-0000-7000-8000-000000000007", "90000000-0000-7000-8000-000000000008"
PCS, VATABLE = "60000000-0000-7000-8000-000000000001", "50000000-0000-7000-8000-000000000002"

passed, failed = 0, 0
RUN = uuid.uuid4().hex[:6].upper()  # makes codes unique per run


def call(method, path, body=None, token=None, headers=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            raw = r.read()
            return r.status, (json.loads(raw) if raw else {})
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except ValueError:
            return e.code, {"raw": raw.decode(errors="replace")}


def check(label, status, body, want):
    global passed, failed
    wants = want if isinstance(want, (list, tuple)) else [want]
    if status in wants:
        passed += 1
        print(f"PASS  {label}  [{status}]")
    else:
        failed += 1
        err = body.get("error") if isinstance(body, dict) else None
        print(f"FAIL  {label}: got {status}, want {want}: {body.get('message') if isinstance(body, dict) else body} {err or ''}")
    return body.get("response") if isinstance(body, dict) else None


def step(label, method, path, want=200, body=None, token=None, headers=None):
    s, b = call(method, path, body, token, headers)
    return check(label, s, b, want)


def login(email, slug="demo-group"):
    r = step(f"login {email}", "POST", "/auth/login", 200, {"email": email, "password": PASSWORD, "tenant_slug": slug})
    return r["session"]["access_token"]["token"] if r and r.get("session") else None


def main():
    print(f"== smoke test against {BASE}")
    owner = login("owner@demo.test")
    cashier = login("cashier@xyz.test")
    if not owner:
        sys.exit("cannot log in as owner; set the seed password first")

    # ---------------------------------------------------------- phase 0-1 --
    step("auth/me", "GET", "/auth/me", 200, token=owner)
    step("tenant profile", "GET", "/tenant", 200, token=owner)
    step("tenant features", "GET", "/tenant/features", 200, token=owner)
    step("put setting", "PUT", "/tenant/settings/pos.offline_max_hours", 200, {"value": 72}, owner)
    step("org units", "GET", "/org/units", 200, token=owner)
    step("locations (owner sees all)", "GET", "/org/locations", 200, token=owner)
    locs = step("locations (cashier scoped)", "GET", "/org/locations", 200, token=cashier)
    if locs is not None and {l["id"] for l in locs} != {S014}:
        check("cashier sees only STORE_014", 0, {}, 200)
    step("cashier cannot read STORE_001 terminals", "GET", f"/org/locations/{S001}/terminals", 403, token=cashier)
    step("iam roles", "GET", "/iam/roles", 200, token=owner)
    step("iam memberships", "GET", "/iam/memberships", 200, token=owner)
    step("cashier lacks iam.manage", "GET", "/iam/roles", 403, token=cashier)
    step("catalog products", "GET", "/catalog/products?q=cola", 200, token=owner)
    step("catalog uoms", "GET", "/catalog/uoms", 200, token=owner)
    step("catalog scan barcode", "GET", f"/catalog/scan/4800000000017?location_id={S001}", 200, token=owner)
    step("catalog changes feed", "GET", "/catalog/changes/variants?since=0&limit=5", 200, token=owner)
    p = step("create product", "POST", "/catalog/products", 201, {
        "owner_org_unit_id": ROOT, "code": f"MUG{RUN}", "name": "Coffee mug", "base_uom_id": PCS,
        "tax_category_id": VATABLE, "variants": [{"sku": f"MUG{RUN}", "barcodes": [{"barcode": f"99{RUN}01", "barcode_type": "INTERNAL"}]}]}, owner)
    if p:
        step("update product (stale version)", "PATCH", f"/catalog/products/{p['id']}", 409, {"version": 99, "name": "x"}, owner)
        step("update product", "PATCH", f"/catalog/products/{p['id']}", 200, {"version": p["version"], "name": "Coffee mug 350ml"}, owner)
    step("pricing resolve", "GET", f"/pricing/resolve?location_id={S001}&variant_id={COLA}&uom_id={PCS}&qty=1", 200, token=owner)
    q = step("pricing quote", "POST", "/pricing/quote", 200, {"location_id": S001, "lines": [{"barcode": "4800000000017", "qty": "2"}]}, owner)
    if q and q["subtotal"] != "70":
        check(f"quote subtotal 70 (got {q['subtotal']})", 0, {}, 200)
    step("validation error shape", "POST", "/catalog/products", 422, {"code": ""}, owner)
    role = step("create role", "POST", "/iam/roles", 201, {"code": f"SUP{RUN}", "name": "Supervisor", "permissions": ["sales.sell", "sales.void"]}, owner)
    if role:
        step("assign role to cashier @ NCR", "POST", "/iam/memberships/d1000000-0000-7000-8000-000000000002/roles", 201,
             {"role_id": role["id"], "org_unit_id": NCR}, owner)
        asg = step("list cashier roles", "GET", "/iam/memberships/d1000000-0000-7000-8000-000000000002/roles", 200, token=owner)
        mine = [a for a in (asg or []) if a["role_id"] == role["id"]]
        if mine:
            step("revoke role", "DELETE", f"/iam/memberships/d1000000-0000-7000-8000-000000000002/roles/{mine[0]['id']}", 204, token=owner)
    step("set price (dated row)", "POST", "/pricing/price-lists/a1000000-0000-7000-8000-000000000001/items", 201,
         {"variant_id": TEE_RED, "uom_id": PCS, "price": "299"}, owner)
    step("price list items", "GET", "/pricing/price-lists/a1000000-0000-7000-8000-000000000001/items?current=true", 200, token=owner)
    loc = step("create location under LE_HQ", "POST", "/org/locations", 201,
               {"parent_id": LE_HQ, "code": f"S{RUN}", "name": "Pop-up store", "location_type": "store"}, owner)
    if loc:
        term = step("create terminal", "POST", f"/org/locations/{loc['id']}/terminals", 201, {"code": "POS-01", "name": "Lane 1"}, owner)
        if term:
            step("activate terminal", "PATCH", f"/org/terminals/{term['id']}", 200, {"version": term["version"], "status": "active"}, owner)
    step("reserve receipt block (offline)", "POST", "/org/document-sequences/41000000-0000-7000-8000-000000000001/blocks", 201,
         {"terminal_id": TERM_S001, "size": 100}, owner)

    # ------------------------------------------------------------ phase 2 --
    step("inventory balances", "GET", "/inventory/balances", 200, token=owner)
    rc = step("create reason code", "POST", "/inventory/reason-codes", 201, {"code": f"FOUND{RUN}", "name": "Found", "direction": "in"}, owner)
    adj = step("create+post adjustment (+20 tee @WH)", "POST", "/inventory/adjustments", 201, {
        "location_id": WH, "reason_code_id": rc["id"] if rc else None, "post": True,
        "lines": [{"variant_id": TEE_RED, "qty": "20", "unit_cost": "120"}]}, owner)
    if adj and adj["status"] != "posted":
        check("adjustment posted", 0, {}, 200)
    tr = step("create transfer WH -> S001", "POST", "/inventory/transfers", 201, {
        "source_location_id": WH, "dest_location_id": S001, "lines": [{"variant_id": TEE_RED, "qty_requested": "5"}]}, owner)
    if tr:
        step("ship transfer", "POST", f"/inventory/transfers/{tr['id']}/ship", 200, {}, owner)
        line = tr["lines"][0]["id"]
        r = step("receive 3 of 5", "POST", f"/inventory/transfers/{tr['id']}/receive", 200, {"lines": [{"line_id": line, "qty": "3"}]}, owner)
        if r and r["status"] != "partially_received":
            check("transfer partially_received", 0, {}, 200)
        step("receive rest", "POST", f"/inventory/transfers/{tr['id']}/receive", 200, {}, owner)
    ct = step("create spot count @S001", "POST", "/inventory/counts", 201, {"location_id": S001, "count_type": "spot", "variant_ids": [TEE_RED]}, owner)
    if ct:
        started = step("start count", "POST", f"/inventory/counts/{ct['id']}/start", 200, None, owner)
        system = float(started["lines"][0]["system_qty"]) if started else 0
        step("enter count (one missing)", "PUT", f"/inventory/counts/{ct['id']}/entries", 200,
             {"entries": [{"variant_id": TEE_RED, "counted_qty": str(system - 1)}]}, owner)
        c = step("post count", "POST", f"/inventory/counts/{ct['id']}/post", 200, None, owner)
        if c and c["lines"][0]["variance"] != "-1":
            check(f"count variance -1 (got {c['lines'][0]['variance']})", 0, {}, 200)
    res = step("reserve stock", "POST", "/inventory/reservations", 201, {"location_id": S001, "variant_id": TEE_RED, "qty": "1"}, owner)
    if res:
        step("release reservation", "POST", f"/inventory/reservations/{res['id']}/release", 200, {}, owner)
    step("upsert replenishment rule", "PUT", "/inventory/replenishment-rules", 200, {"org_unit_id": NCR, "variant_id": TEE_RED, "reorder_point": "10", "max_qty": "40"}, owner)
    step("replenishment status", "GET", f"/inventory/replenishment-status?location_id={WH}", 200, token=owner)
    step("movements", "GET", f"/inventory/movements?location_id={WH}", 200, token=owner)
    step("cashier cannot adjust", "POST", "/inventory/adjustments", 403, {"location_id": S014, "lines": [{"variant_id": TEE_RED, "qty": "1"}]}, cashier)

    phase3(owner, cashier)
    phase4(owner, cashier)
    phase5(owner, cashier)
    phase6_7(owner, cashier)

    print(f"\n== {passed} passed, {failed} failed")


TABLE_T1, BAR = "b6000000-0000-7000-8000-000000000011", "b6000000-0000-7000-8000-000000000021"
PEARL_OPT = "93000000-0000-7000-8000-000000000003"


def phase6_7(owner, cashier):
    # ------------------------------------------------------------ phase 6 --
    import datetime
    today = datetime.date.today()
    rr = step("refresh reports", "POST", "/reports/refresh", 200,
              {"from": str(today - datetime.timedelta(days=1)), "to": str(today + datetime.timedelta(days=1))}, owner)
    if rr and rr["sales_rows"] == 0:
        check("refresh produced sales rows", 0, {}, 200)
    step("daily sales by variant", "GET", "/reports/daily-sales?group_by=variant", 200, token=owner)
    step("daily tenders", "GET", "/reports/daily-tenders", 200, token=owner)
    step("stock snapshot", "GET", "/reports/stock-snapshot", 200, token=owner)
    step("cashier cannot read reports", "GET", "/reports/daily-sales", 403, token=cashier)

    # ------------------------------------------------------------ phase 7 --
    sess = step("open session (F&B)", "POST", "/sales/cash-sessions", 201, {"terminal_id": TERM_S001}, owner)
    step("floor tables", "GET", f"/fnb/tables?location_id={S001}", 200, token=owner)
    o = step("open tab on T1", "POST", "/fnb/orders", 201, {"table_id": TABLE_T1, "covers": 2, "terminal_id": TERM_S001}, owner)
    if o:
        step("second tab on T1 refused", "POST", "/fnb/orders", 422, {"table_id": TABLE_T1}, owner)
        o = step("add items", "POST", f"/fnb/orders/{o['id']}/items", 200, {"items": [
            {"variant_id": MILKTEA, "qty": "2", "modifiers": [{"modifier_option_id": PEARL_OPT}]},
            {"variant_id": BURGER, "qty": "1", "course": 2}]}, owner)
        step("fire all", "POST", f"/fnb/orders/{o['id']}/fire", 200, {}, owner)
        tk = step("bar display", "GET", f"/fnb/kitchen-tickets?station_id={BAR}", 200, token=owner)
        if tk is not None and len(tk) != 1:
            check(f"one BAR ticket (got {len(tk)})", 0, {}, 200)
        if tk:
            step("bump bar ticket", "POST", f"/fnb/kitchen-tickets/{tk[0]['id']}/status", 200, {"status": "bumped"}, owner)
        paid = step("pay the tab", "POST", f"/fnb/orders/{o['id']}/close", 200, {"client_txn_id": str(uuid.uuid4()),
                    "payments": [{"tender_type_id": CASH, "amount": "400"}]}, owner)
        if paid and paid.get("total") not in ("340", 340, 340.0):
            check(f"tab total 340 (got {paid.get('total')})", 0, {}, 200)
        t = step("table after payment", "GET", f"/fnb/tables?location_id={S001}", 200, token=owner)
        if t and next((x["status"] for x in t if x["id"] == TABLE_T1), None) != "cleaning":
            check("T1 is cleaning", 0, {}, 200)
        step("table ready again", "PATCH", f"/fnb/tables/{TABLE_T1}/status", 200, {"status": "available"}, owner)
    res = step("book T2", "POST", "/fnb/reservations", 201, {"location_id": S001, "table_id": "b6000000-0000-7000-8000-000000000012",
               "guest_name": "Smoke", "party_size": 2,
               "reserved_for": (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(days=2)).isoformat()}, owner)
    if res:
        step("cancel booking", "PATCH", f"/fnb/reservations/{res['id']}/status", 200, {"version": res["version"], "status": "cancelled"}, owner)
    step("cashier (STORE_014) sees no STORE_001 tables", "GET", f"/fnb/tables?location_id={S001}", 403, token=cashier)
    if sess:
        cur = step("session before close", "GET", f"/sales/cash-sessions/{sess['id']}", 200, token=owner)
        step("close session", "POST", f"/sales/cash-sessions/{sess['id']}/close", 200,
             {"counted_cash": cur["expected_now"] if cur else "0"}, owner)


def upload(path, token, job_type, csv_text):
    """multipart/form-data POST without third-party libraries"""
    boundary = "----smoke" + uuid.uuid4().hex
    body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"type\"\r\n\r\n{job_type}\r\n"
            f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{job_type}.csv\"\r\n"
            f"Content-Type: text/csv\r\n\r\n{csv_text}\r\n--{boundary}--\r\n").encode()
    req = urllib.request.Request(BASE + path, data=body, method="POST")
    req.add_header("Content-Type", f"multipart/form-data; boundary={boundary}")
    req.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, json.loads(r.read())
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b"{}")


WEBHOOK_URL = None  # set by --webhook <url> <secret-file>


def phase5(owner, cashier):
    # ------------------------------------------------------------ phase 5 --
    # Idempotency-Key: same request twice -> one execution, replayed response
    key = {"Idempotency-Key": "smoke-" + uuid.uuid4().hex}
    body = {"name": f"Idem {RUN}", "phone": f"+63922{RUN}"}
    s1, b1 = call("POST", "/crm/customers", body, owner, key)
    s2, b2 = call("POST", "/crm/customers", body, owner, key)
    check("idempotent POST replays the first response", s2, b2, 201)
    if b1.get("response") and b2.get("response") and b1["response"]["id"] != b2["response"]["id"]:
        check("same customer id on replay", 0, {}, 200)
    s3, b3 = call("POST", "/crm/customers", {"name": "different"}, owner, key)
    check("same key with a different body is refused", s3, b3, 422)

    if WEBHOOK_URL:
        wh = step("create webhook", "POST", "/integration/webhooks", 201,
                  {"name": "smoke", "url": WEBHOOK_URL[0], "event_types": ["sale.*"]}, owner)
        if wh:
            with open(WEBHOOK_URL[1], "w") as f:
                f.write(wh["secret"])
    step("list webhooks", "GET", "/integration/webhooks", 200, token=owner)
    step("put external ref", "PUT", "/integration/external-refs", 200, {"system": "shopify", "entity_type": "variant",
         "entity_id": COLA, "external_id": f"gid://shopify/ProductVariant/{RUN}"}, owner)
    step("find external ref", "GET", "/integration/external-refs?system=shopify&entity_type=variant", 200, token=owner)

    s, b = upload("/integration/imports", owner, "products",
                  "code,name,sku,barcode,base_uom_code,tax_category_code\n"
                  f"IMP{RUN}A,Imported A,IMP{RUN}A,77{RUN}01,PCS,VATABLE\n"
                  f"IMP{RUN}B,Imported B,,,PCS,NO_SUCH_TAX\n")
    job = check("CSV product import (1 good, 1 bad row)", s, b, 201)
    if job and (job["succeeded_rows"] != 1 or job["failed_rows"] != 1 or job["status"] != "partially_completed"):
        check(f"import counts 1/1 partially_completed (got {job['succeeded_rows']}/{job['failed_rows']} {job['status']})", 0, {}, 200)
    s, b = upload("/integration/imports", owner, "prices",
                  f"price_list_code,sku,uom_code,price\nHQ_RETAIL,IMP{RUN}A,PCS,49.50\n")
    check("CSV price import", s, b, 201)
    s, b = upload("/integration/imports", owner, "opening_stock",
                  f"location_code,sku,qty,unit_cost\nSTORE_001,IMP{RUN}A,12,20\n")
    check("CSV opening stock import", s, b, 201)

    step("audit log (price lists)", "GET", "/audit/logs?entity_type=pricing.price_list_items", 200, token=owner)
    step("business events", "GET", "/audit/business-events", 200, token=owner)
    step("cashier cannot read audit", "GET", "/audit/logs", 403, token=cashier)
    step("cashier cannot manage integrations", "GET", "/integration/webhooks", 403, token=cashier)
    if WEBHOOK_URL:  # a sale for the worker to deliver
        sess = step("open session (webhook sale)", "POST", "/sales/cash-sessions", 201, {"terminal_id": TERM_S001}, owner)
        step("sale for webhook", "POST", "/sales/sales", 201, {"client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
             "lines": [{"variant_id": COLA, "qty": "1"}], "payments": [{"tender_type_id": CASH, "amount": "35"}]}, owner)
        if sess:
            step("close session", "POST", f"/sales/cash-sessions/{sess['id']}/close", 200, {"counted_cash": "35"}, owner)


GIFT, MARIA = "b1000000-0000-7000-8000-000000000005", "b2000000-0000-7000-8000-000000000002"


def phase4(owner, cashier):
    # ------------------------------------------------------------ phase 4 --
    sup = step("create supplier", "POST", "/purchasing/suppliers", 201,
               {"owner_org_unit_id": ROOT, "code": f"SUP{RUN}", "name": "Smoke Supplier", "currency_code": "PHP"}, owner)
    if not sup:
        return
    step("supplier cost", "POST", "/purchasing/supplier-items", 201, {"supplier_id": sup["id"], "variant_id": TEE_BLU,
         "purchase_uom_id": PCS, "cost": "95", "currency_code": "PHP", "pack_multiple": "6", "moq": "6"}, owner)
    po = step("create PO", "POST", "/purchasing/purchase-orders", 201, {"ship_to_location_id": WH, "supplier_id": sup["id"],
              "currency_code": "PHP", "lines": [{"variant_id": TEE_BLU, "uom_id": PCS, "qty_ordered": "12", "unit_cost": "95"}]}, owner)
    if po:
        step("cashier cannot approve", "POST", f"/purchasing/purchase-orders/{po['id']}/approve", 403, {}, cashier)
        a = step("approve PO", "POST", f"/purchasing/purchase-orders/{po['id']}/approve", 200, {}, owner)
        line = a["lines"][0]["id"] if a else None
        g = step("receive 5 of 12", "POST", "/purchasing/goods-receipts", 201, {"po_id": po["id"], "location_id": WH,
                 "supplier_id": sup["id"], "currency_code": "PHP", "post": True,
                 "lines": [{"po_line_id": line, "variant_id": TEE_BLU, "uom_id": PCS, "qty": "5", "unit_cost": "95"}]}, owner)
        if g and g["status"] != "posted":
            check("receipt posted", 0, {}, 200)
        p2 = step("PO after receipt", "GET", f"/purchasing/purchase-orders/{po['id']}", 200, token=owner)
        if p2 and p2["status"] != "partially_received":
            check(f"PO partially_received (got {p2['status']})", 0, {}, 200)
        step("close PO", "POST", f"/purchasing/purchase-orders/{po['id']}/close", 200, {}, owner)
    step("replenishment rule (WH tee blue)", "PUT", "/inventory/replenishment-rules", 200,
         {"org_unit_id": "10000000-0000-7000-8000-000000000006", "variant_id": TEE_BLU, "reorder_point": "1000",
          "max_qty": "1100", "preferred_supplier_id": sup["id"]}, owner)
    sg = step("suggested orders", "POST", "/purchasing/suggested-orders", 201, {"location_id": WH}, owner)
    if sg and not sg["purchase_orders"]:
        check("a suggested PO was created", 0, {}, 200)
    tr = step("inter-company transfer WH -> S014", "POST", "/inventory/transfers", 201, {
        "source_location_id": WH, "dest_location_id": S014, "lines": [{"variant_id": TEE_BLU, "qty_requested": "2"}]}, owner)
    if tr:
        step("ship inter-company transfer", "POST", f"/inventory/transfers/{tr['id']}/ship", 200, {}, owner)
        ic = step("inter-company documents", "GET", f"/purchasing/intercompany-documents?transfer_id={tr['id']}", 200, token=owner)
        if ic is not None and (len(ic) != 2 or ic[0]["total"] != ic[1]["total"]):
            check("two inter-company docs with matching totals", 0, {}, 200)
    step("franchise royalty basis", "GET", "/purchasing/franchise-sales-basis", 200, token=owner)
    gc = step("issue gift card", "POST", "/stored-value/accounts", 201, {"kind": "gift_card", "currency_code": "PHP", "amount": "300"}, owner)
    sess = step("open session (gift card sale)", "POST", "/sales/cash-sessions", 201, {"terminal_id": TERM_S001, "opening_float": "0"}, owner)
    if gc:
        step("sale paid by gift card", "POST", "/sales/sales", 201, {"client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
             "customer_id": MARIA, "lines": [{"variant_id": COLA, "qty": "4"}],
             "payments": [{"tender_type_id": GIFT, "amount": "140", "stored_value_account_id": gc["id"]}]}, owner)
        acct = step("gift card balance", "GET", f"/stored-value/accounts/{gc['id']}", 200, token=owner)
        if acct and acct["balance"] != "160":
            check(f"gift card 300 - 140 = 160 (got {acct['balance']})", 0, {}, 200)
    la = step("loyalty accounts (maria)", "GET", f"/loyalty/accounts?customer_id={MARIA}", 200, token=owner)
    if la is not None and (not la or la[0]["points_balance"] != "1"):
        check(f"maria earned 1 point (got {la})", 0, {}, 200)
    if sess:
        step("close session", "POST", f"/sales/cash-sessions/{sess['id']}/close", 200, {"counted_cash": "0"}, owner)


CASH, USD_CASH, CARD = "b1000000-0000-7000-8000-000000000001", "b1000000-0000-7000-8000-000000000002", "b1000000-0000-7000-8000-000000000003"
TERM_S014 = "40000000-0000-7000-8000-000000000002"


def phase3(owner, cashier):
    # ------------------------------------------------------------ phase 3 --
    step("tender types", "GET", "/sales/tender-types", 200, token=owner)
    step("tenders at S001", "GET", f"/sales/locations/{S001}/tenders", 200, token=owner)
    cust = step("create customer", "POST", "/crm/customers", 201, {"name": "Juan Dela Cruz", "phone": f"+6391{RUN}"}, owner)
    step("search customers", "GET", "/crm/customers?q=Juan", 200, token=owner)
    sess = step("open cash session", "POST", "/sales/cash-sessions", 201, {"terminal_id": TERM_S001, "opening_float": "1000"}, owner)
    step("second session refused", "POST", "/sales/cash-sessions", 422, {"terminal_id": TERM_S001, "opening_float": "0"}, owner)
    txn = str(uuid.uuid4())
    sale = {"client_txn_id": txn, "terminal_id": TERM_S001, "customer_id": cust["id"] if cust else None,
            "lines": [{"variant_id": COLA, "qty": "2"}], "payments": [{"tender_type_id": CASH, "amount": "100"}]}
    s1 = step("post sale", "POST", "/sales/sales", 201, sale, owner)
    s1b = step("re-post same client_txn_id", "POST", "/sales/sales", 201, sale, owner)
    if s1 and s1b and not (s1b["duplicate"] and s1b["sale_id"] == s1["sale_id"]):
        check("duplicate returns same sale", 0, {}, 200)
    if s1:
        d = step("get sale", "GET", f"/sales/sales/{s1['sale_id']}", 200, token=owner)
        if d and (d["total"] != "70" or d["change_total"] != "30" or d["vat_amount"] != "7.5"):
            check(f"sale totals 70/30/7.5 (got {d['total']}/{d['change_total']}/{d['vat_amount']})", 0, {}, 200)
    sc = step("SC discount sale", "POST", "/sales/sales", 201, {
        "client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
        "lines": [{"variant_id": COLA, "qty": "1", "discounts": [{"discount_type_id": sc_id(owner),
                   "captured": {"id_no": "OSCA-1", "name": "Lola"}}]}],
        "payments": [{"tender_type_id": CASH, "amount": "25"}]}, owner)
    if sc and sc["total"] != "25":
        check(f"SC total 25 (got {sc['total']})", 0, {}, 200)
    usd = step("USD cash sale, PHP change", "POST", "/sales/sales", 201, {
        "client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
        "lines": [{"variant_id": COLA, "qty": "2"}], "payments": [{"tender_type_id": USD_CASH, "amount": "2"}]}, owner)
    if usd and usd["change"] != "47":
        check(f"USD change 47 (got {usd['change']})", 0, {}, 200)
    step("short payment rejected", "POST", "/sales/sales", 422, {
        "client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
        "lines": [{"variant_id": COLA, "qty": "2"}], "payments": [{"tender_type_id": CASH, "amount": "10"}]}, owner)
    v = step("sale to void", "POST", "/sales/sales", 201, {
        "client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
        "lines": [{"variant_id": COLA, "qty": "1"}], "payments": [{"tender_type_id": CASH, "amount": "35"}]}, owner)
    if v:
        vs = step("void sale", "POST", f"/sales/sales/{v['sale_id']}/void", 200, {"reason": "wrong item"}, owner)
        if vs and vs["status"] != "voided":
            check("sale voided", 0, {}, 200)
        step("void twice refused", "POST", f"/sales/sales/{v['sale_id']}/void", 422, {"reason": "again"}, owner)
    if s1:
        d = step("sale for return", "GET", f"/sales/sales/{s1['sale_id']}", 200, token=owner)
        line = d["lines"][0]["id"] if d else None
        r = step("partial return", "POST", "/sales/returns", 201, {
            "client_txn_id": str(uuid.uuid4()), "original_sale_id": s1["sale_id"], "terminal_id": TERM_S001,
            "reason": "dented", "lines": [{"original_line_id": line, "qty": "1"}],
            "refunds": [{"tender_type_id": CASH, "amount": "35"}]}, owner)
        step("over-return refused", "POST", "/sales/returns", 422, {
            "client_txn_id": str(uuid.uuid4()), "original_sale_id": s1["sale_id"], "terminal_id": TERM_S001,
            "reason": "x", "lines": [{"original_line_id": line, "qty": "2"}],
            "refunds": [{"tender_type_id": CASH, "amount": "70"}]}, owner)
        if r:
            step("get return", "GET", f"/sales/returns/{r['return_id']}", 200, token=owner)
    step("sync batch", "POST", "/sales/sync", 200, {"terminal_id": TERM_S001, "batch_id": str(uuid.uuid4()), "sales": [
        {"client_txn_id": str(uuid.uuid4()), "lines": [{"variant_id": COLA, "qty": "1"}],
         "payments": [{"tender_type_id": CARD, "amount": "35", "reference": "OFF1"}]}]}, owner)
    step("list sales", "GET", f"/sales/sales?location_id={S001}", 200, token=owner)
    if sess:
        step("pay out", "POST", f"/sales/cash-sessions/{sess['id']}/operations", 200, {"type": "pay_out", "amount": "20", "reason": "ice"}, owner)
        step("x reading", "POST", f"/sales/cash-sessions/{sess['id']}/x-reading", 201, {}, owner)
        cur = step("session detail", "GET", f"/sales/cash-sessions/{sess['id']}", 200, token=owner)
        c = step("close session", "POST", f"/sales/cash-sessions/{sess['id']}/close", 200,
                 {"counted_cash": cur["expected_now"] if cur else "0"}, owner)
        if c and c["variance"] != "0":
            check(f"variance 0 (got {c['variance']})", 0, {}, 200)
    if s1:
        z = step("z reading", "POST", f"/sales/terminals/{TERM_S001}/z-reading", 201, {"business_date": s1["business_date"]}, owner)
        step("second z refused", "POST", f"/sales/terminals/{TERM_S001}/z-reading", 422, {"business_date": s1["business_date"]}, owner)
    step("fiscal counters", "GET", f"/sales/terminals/{TERM_S001}/fiscal-counters", 200, token=owner)
    # scope / permissions
    step("cashier cannot sell at STORE_001", "POST", "/sales/sales", 403, {
        "client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S001,
        "lines": [{"variant_id": COLA, "qty": "1"}], "payments": [{"tender_type_id": CASH, "amount": "35"}]}, cashier)
    step("cashier price override refused", "POST", "/sales/sales", 403, {
        "client_txn_id": str(uuid.uuid4()), "terminal_id": TERM_S014,
        "lines": [{"variant_id": COLA, "qty": "1", "unit_price": "1"}], "payments": [{"tender_type_id": CASH, "amount": "1"}]}, cashier)
    step("cashier cannot void", "POST", f"/sales/sales/{s1['sale_id'] if s1 else uuid.uuid4()}/void", 403, {"reason": "x"}, cashier)


_sc = None


def sc_id(token):
    global _sc
    if _sc is None:
        s, b = call("GET", "/pricing/discount-types", token=token)
        _sc = next((d["id"] for d in (b.get("response") or []) if d["code"] == "SC"), None) if s == 200 else None
    return _sc
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    if "--webhook" in sys.argv:  # --webhook <receiver-url> <secret-file>
        i = sys.argv.index("--webhook")
        WEBHOOK_URL = (sys.argv[i + 1], sys.argv[i + 2])
        del sys.argv[i:i + 3]
        BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://localhost:8000").rstrip("/") + "/api/v1"
        PASSWORD = sys.argv[2] if len(sys.argv) > 2 else "Passw0rd!"
    main()
