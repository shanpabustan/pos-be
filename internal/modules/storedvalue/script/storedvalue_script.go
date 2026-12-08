// Package script: stored value SQL (all balance changes go through sales.sv_post).
package script

const accountCols = `id, account_no::text AS account_no, kind, customer_id, currency_code, balance, status, issued_at, expires_at, version`

const Issue = `SELECT ` + accountCols + ` FROM sales.issue_stored_value(?, ?, ?, ?, ?, ?, 'manual', NULL)`

const ListAccounts = `SELECT ` + accountCols + ` FROM sales.stored_value_accounts
 WHERE tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR account_no = ?::citext) AND (?::uuid IS NULL OR customer_id = ?)
   AND (?::text IS NULL OR kind = ?)
 ORDER BY issued_at DESC LIMIT ? OFFSET ?`

const GetAccount = `SELECT ` + accountCols + ` FROM sales.stored_value_accounts WHERE tenant_id = app.current_tenant_id() AND id = ?`

const Ledger = `
SELECT id, entry_type, amount, business_date, source_doc_type, source_doc_id, notes, created_at
  FROM sales.stored_value_ledger WHERE tenant_id = app.current_tenant_id() AND account_id = ?
 ORDER BY created_at DESC LIMIT 200`

const Post = `SELECT id FROM sales.sv_post(?, ?, ?, 'manual', NULL, ?)`

const SetStatus = `
UPDATE sales.stored_value_accounts SET status = ?
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + accountCols

const AccountExists = `SELECT EXISTS (SELECT 1 FROM sales.stored_value_accounts WHERE tenant_id = app.current_tenant_id() AND id = ?)`
