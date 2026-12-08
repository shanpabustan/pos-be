// Package script: CRM SQL (tenant transaction / RLS).
package script

const groupCols = `id, code::text AS code, name, description, status, version`

const ListGroups = `SELECT ` + groupCols + ` FROM crm.customer_groups
 WHERE tenant_id = app.current_tenant_id() ORDER BY name`

const InsertGroup = `
INSERT INTO crm.customer_groups (tenant_id, code, name, description)
VALUES (app.current_tenant_id(), ?, ?, ?) RETURNING ` + groupCols

const customerCols = `id, customer_no, name, phone, email::text AS email, birth_date, tax_id, addresses, consent,
       home_location_id, customer_group_id, status, notes, tags, created_at, version`

const ListCustomers = `
SELECT ` + customerCols + ` FROM crm.customers
 WHERE tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR status = ?)
   AND (?::uuid IS NULL OR customer_group_id = ?)
   AND (?::text IS NULL OR customer_no = ? OR phone = ? OR email = ?::citext
        OR lower(name) LIKE lower(?) || '%')
 ORDER BY name
 LIMIT ? OFFSET ?`

const GetCustomer = `SELECT ` + customerCols + ` FROM crm.customers
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const InsertCustomer = `
INSERT INTO crm.customers (tenant_id, customer_no, name, phone, email, birth_date, tax_id, addresses, consent,
                           home_location_id, customer_group_id, notes, tags)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?::date, ?, COALESCE(?::jsonb, '[]'::jsonb), COALESCE(?::jsonb, '{}'::jsonb),
        ?, ?, ?, COALESCE(?::text[], '{}'))
RETURNING ` + customerCols

const UpdateCustomer = `
UPDATE crm.customers
   SET name = COALESCE(?, name), phone = COALESCE(?, phone), email = COALESCE(?::citext, email),
       birth_date = COALESCE(?::date, birth_date), tax_id = COALESCE(?, tax_id),
       addresses = COALESCE(?::jsonb, addresses), consent = COALESCE(?::jsonb, consent),
       home_location_id = COALESCE(?, home_location_id), customer_group_id = COALESCE(?, customer_group_id),
       status = COALESCE(?, status), notes = COALESCE(?, notes), tags = COALESCE(?::text[], tags)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ? AND status <> 'anonymized'
RETURNING ` + customerCols

const CustomerExists = `SELECT EXISTS (SELECT 1 FROM crm.customers WHERE tenant_id = app.current_tenant_id() AND id = ?)`

const Anonymize = `SELECT ` + customerCols + ` FROM crm.anonymize_customer(?)`
