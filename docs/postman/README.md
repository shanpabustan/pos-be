# Postman collection

- `pos-mms.postman_collection.json` holds 245 requests in 19 folders, one folder per module.
- `pos-mms-local.postman_environment.json` sets `baseUrl` and `password`.
- `samples/*.csv` holds the files for the CSV import requests.

## Use

1. Import both JSON files into Postman and select the **POS/MMS local** environment.
   - Set `baseUrl`; the default is `http://localhost:8000`.
2. Load the database with `seed/01`, `seed/02` and `seed/03`, and give the seed users a password.
   - You can get a hash from `POST /api/v1/utility/hash-password`.
   - The default password is `Passw0rd!`.
3. Run **01 Auth → Login owner** first.
   - It saves `ownerToken`, `refreshToken` and `userToken`, and sets `runId`, which keeps the codes created in this run unique.
   - Every request uses `ownerToken` by default. Some requests override it with `cashierToken`, `userToken` or no auth.
4. Run the folders in order (Collection Runner works).
   - Requests save the IDs they create (`productId`, `saleId`, `poId`, …) for the requests after them.
   - Each request also tests that it gets the expected status, including the deliberate 401, 403, 409 and 422 cases.
5. For the CSV import requests, set Postman's working directory to `docs/postman` so it finds `samples/…`.

Folders **17 Platform console** and **18 POS device** sign in as `admin@platform.test`. They:

- provision a new tenant with a store and terminal;
- create, edit and retire a plan, and refuse a module outside the plan until it is an add-on;
- set a deal (add-on, max 2 terminals), move to Growth, record a payment, extend, schedule and undo a cancellation;
- read usage, the settings catalog and tenant settings (with typed validation), the subscription list and the dashboard;
- open a support session and, with its token, add a cashier with a PIN, hit the terminal limit, and issue a pairing code;
- end the session;
- pair a device and sign the cashier in with the PIN;
- as the owner, create a product with a tax category and price it, switch to a closed assortment, and range the product at the store;
- sell online, then upload a sale rung up offline (`/devices/sync`, using the offline roster);
- close the till against the expected cash, then unpair the device.

Run 17 before 18. Together they don't depend on the earlier folders.

The collection is written for a disposable database: it creates records, posts sales and shifts stock.

## Regenerate / verify

```sh
python scripts/postman_collection.py                       # rewrite the JSON files
python scripts/postman_collection.py --run http://localhost:8099 [password]   # also replay every request against a live API
```

Edit the request list in `scripts/postman_collection.py` rather than editing the JSON by hand.
