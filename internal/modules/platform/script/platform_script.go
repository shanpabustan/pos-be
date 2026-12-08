// Package script: platform module SQL. All statements run inside a tenant
// transaction; RLS limits rows to app.current_tenant_id().
package script

const GetTenant = `
SELECT id, slug::text AS slug, name, status, country_code, base_currency,
       default_timezone, default_locale, created_at
  FROM platform.tenants
 WHERE id = app.current_tenant_id()`

// Every platform module, with this tenant's switch (core modules are always on).
const ListFeatures = `
SELECT m.code AS module_code, m.name, m.is_core,
       (m.is_core OR COALESCE(f.is_enabled, false)) AS is_enabled,
       COALESCE(f.config, '{}'::jsonb) AS config
  FROM platform.modules m
  LEFT JOIN platform.tenant_features f
         ON f.module_code = m.code AND f.tenant_id = app.current_tenant_id()
 ORDER BY m.is_core DESC, m.code`

const ListSettings = `
SELECT key, value, updated_at, version
  FROM platform.tenant_settings
 WHERE tenant_id = app.current_tenant_id()
 ORDER BY key`

const GetSetting = `
SELECT key, value, updated_at, version
  FROM platform.tenant_settings
 WHERE tenant_id = app.current_tenant_id() AND key = ?`

const UpsertSetting = `
INSERT INTO platform.tenant_settings (tenant_id, key, value)
VALUES (app.current_tenant_id(), ?, ?::jsonb)
ON CONFLICT (tenant_id, key) DO UPDATE SET value = EXCLUDED.value
RETURNING key, value, updated_at, version`

const DeleteSetting = `
DELETE FROM platform.tenant_settings
 WHERE tenant_id = app.current_tenant_id() AND key = ?`
