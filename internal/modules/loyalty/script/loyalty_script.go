// Package script: loyalty SQL (all point changes go through crm.loyalty_post).
package script

const programCols = `id, code::text AS code, name, currency_code, earn_rules, burn_rules, expiry_months, auto_enroll, is_default, status, version`

const ListPrograms = `SELECT ` + programCols + ` FROM crm.loyalty_programs WHERE tenant_id = app.current_tenant_id() ORDER BY is_default DESC, code`

const InsertProgram = `
INSERT INTO crm.loyalty_programs (tenant_id, code, name, currency_code, earn_rules, burn_rules, expiry_months, auto_enroll, is_default)
VALUES (app.current_tenant_id(), ?, ?, ?, COALESCE(?::jsonb, '{"unit_amount":100,"points_per_unit":1}'::jsonb),
        COALESCE(?::jsonb, '{"point_value":1,"min_points":0}'::jsonb), ?, COALESCE(?, true), ?)
RETURNING ` + programCols

const accountCols = `id, program_id, customer_id, points_balance, lifetime_earned, status, enrolled_at`

const ListAccounts = `SELECT ` + accountCols + ` FROM crm.loyalty_accounts
 WHERE tenant_id = app.current_tenant_id()
   AND (?::uuid IS NULL OR customer_id = ?) AND (?::uuid IS NULL OR program_id = ?)
 ORDER BY enrolled_at DESC LIMIT ? OFFSET ?`

const GetAccount = `SELECT ` + accountCols + ` FROM crm.loyalty_accounts WHERE tenant_id = app.current_tenant_id() AND id = ?`

const AccountLedger = `
SELECT id, entry_type, points, business_date, expires_at, source_doc_type, source_doc_id, notes, created_at
  FROM crm.loyalty_ledger WHERE tenant_id = app.current_tenant_id() AND account_id = ?
 ORDER BY created_at DESC LIMIT 200`

const Enroll = `SELECT (crm.loyalty_account_for(?, true)).id AS id`

const Adjust = `SELECT id FROM crm.loyalty_post(?, 'adjust', ?, 'manual', NULL, ?)`

const Expire = `SELECT crm.loyalty_expire() AS accounts_expired`
