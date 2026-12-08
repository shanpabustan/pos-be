// Package script: org module SQL. All statements run in a tenant
// transaction (RLS). Partial updates use COALESCE(?, col): a NULL/omitted
// field keeps its current value.
package script

const orgUnitCols = `id, parent_id, unit_type, code::text AS code, name, path::text AS path, depth,
       ownership_type, status, attributes, version, created_at, updated_at`

const ListOrgUnits = `
SELECT ` + orgUnitCols + `
  FROM org.org_units
 WHERE tenant_id = app.current_tenant_id()
   AND (?::text IS NULL OR status = ?)
 ORDER BY path`

// The subtree under (and including) a node.
const ListOrgSubtree = `
SELECT ` + orgUnitCols + `
  FROM org.org_units
 WHERE tenant_id = app.current_tenant_id()
   AND path <@ (SELECT path FROM org.org_units WHERE tenant_id = app.current_tenant_id() AND id = ?)
 ORDER BY path`

const GetOrgUnit = `
SELECT ` + orgUnitCols + `
  FROM org.org_units
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

// path/depth are computed by app.tg_tree_path.
const InsertOrgUnit = `
INSERT INTO org.org_units (tenant_id, parent_id, unit_type, code, name, ownership_type, attributes)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?, COALESCE(?::jsonb, '{}'::jsonb))
RETURNING ` + orgUnitCols

const UpdateOrgUnit = `
UPDATE org.org_units
   SET name           = COALESCE(?, name),
       status         = COALESCE(?, status),
       ownership_type = COALESCE(?, ownership_type),
       attributes     = COALESCE(?::jsonb, attributes)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + orgUnitCols

// Re-parenting cascades the whole subtree (app.tg_tree_cascade) and rejects
// cycles and children under locations (triggers).
const MoveOrgUnit = `
UPDATE org.org_units SET parent_id = ?
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + orgUnitCols

const OrgUnitExists = `SELECT EXISTS (SELECT 1 FROM org.org_units WHERE tenant_id = app.current_tenant_id() AND id = ?)`

// ----------------------------------------------------------- legal entities --

const legalEntityCols = `id, org_unit_id, registered_name, trade_name, tax_id, is_vat_registered,
       country_code, functional_currency, address, status, version`

const InsertLegalEntity = `
INSERT INTO org.legal_entities (tenant_id, org_unit_id, registered_name, trade_name, tax_id,
                                is_vat_registered, country_code, functional_currency, address)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, COALESCE(?, true), ?, ?, COALESCE(?::jsonb, '{}'::jsonb))
RETURNING ` + legalEntityCols

const ListLegalEntities = `
SELECT ` + legalEntityCols + `
  FROM org.legal_entities
 WHERE tenant_id = app.current_tenant_id()
 ORDER BY registered_name`

// ---------------------------------------------------------------- locations --

const locationCols = `id, org_unit_id, legal_entity_id, code::text AS code, name, location_type,
       timezone, currency_code, tax_jurisdiction_id, is_sellable, is_stock_holding, address,
       opened_on, closed_on, status, version`

// Master data is scoped by the app: callers see only locations in their scope.
const locationScope = `(app.location_scope_is_all() OR id = ANY (app.current_location_ids()))`

const ListLocations = `
SELECT ` + locationCols + `
  FROM org.locations
 WHERE tenant_id = app.current_tenant_id()
   AND ` + locationScope + `
   AND (?::text IS NULL OR status = ?)
   AND (?::text IS NULL OR location_type = ?)
   AND (?::text IS NULL OR code ILIKE '%' || ? || '%' OR name ILIKE '%' || ? || '%')
 ORDER BY code
 LIMIT ? OFFSET ?`

const GetLocation = `
SELECT ` + locationCols + `
  FROM org.locations
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND ` + locationScope

// legal_entity_id is derived by org.tg_location_derive from the tree.
const InsertLocation = `
INSERT INTO org.locations (tenant_id, org_unit_id, code, name, location_type, timezone, currency_code,
                           is_sellable, is_stock_holding, address, opened_on)
SELECT app.current_tenant_id(), ?, ?, ?, ?,
       COALESCE(?, t.default_timezone), COALESCE(?, t.base_currency),
       COALESCE(?, true), COALESCE(?, true), COALESCE(?::jsonb, '{}'::jsonb), ?::date
  FROM platform.tenants t
 WHERE t.id = app.current_tenant_id()
RETURNING ` + locationCols

const UpdateLocation = `
UPDATE org.locations
   SET name                = COALESCE(?, name),
       status              = COALESCE(?, status),
       is_sellable         = COALESCE(?, is_sellable),
       is_stock_holding    = COALESCE(?, is_stock_holding),
       tax_jurisdiction_id = COALESCE(?, tax_jurisdiction_id),
       address             = COALESCE(?::jsonb, address)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + locationCols

const LocationExists = `SELECT EXISTS (SELECT 1 FROM org.locations WHERE tenant_id = app.current_tenant_id() AND id = ?)`

// ---------------------------------------------------------------- terminals --

const terminalCols = `id, location_id, code::text AS code, name, terminal_type, serial_no,
       fiscal_permit_no, fiscal_machine_id, status, app_version, last_seen_at, last_sync_at,
       settings, version`

const ListTerminals = `
SELECT ` + terminalCols + `
  FROM org.terminals
 WHERE tenant_id = app.current_tenant_id() AND location_id = ?
 ORDER BY code`

const GetTerminal = `
SELECT ` + terminalCols + `
  FROM org.terminals
 WHERE tenant_id = app.current_tenant_id() AND id = ?`

const InsertTerminal = `
INSERT INTO org.terminals (tenant_id, location_id, code, name, terminal_type, serial_no,
                           fiscal_permit_no, fiscal_machine_id)
VALUES (app.current_tenant_id(), ?, ?, ?, COALESCE(NULLIF(?, ''), 'pos'), ?, ?, ?)
RETURNING ` + terminalCols

const UpdateTerminal = `
UPDATE org.terminals
   SET name              = COALESCE(?, name),
       status            = COALESCE(?, status),
       fiscal_permit_no  = COALESCE(?, fiscal_permit_no),
       fiscal_machine_id = COALESCE(?, fiscal_machine_id),
       settings          = COALESCE(?::jsonb, settings)
 WHERE tenant_id = app.current_tenant_id() AND id = ? AND version = ?
RETURNING ` + terminalCols

const TerminalExists = `SELECT EXISTS (SELECT 1 FROM org.terminals WHERE tenant_id = app.current_tenant_id() AND id = ?)`

// ------------------------------------------------------ document numbering --

const sequenceCols = `id, scope_type, scope_id, doc_type, prefix, suffix, padding, next_value,
       reset_policy, timezone, max_value, version`

const ListSequences = `
SELECT ` + sequenceCols + `
  FROM org.document_sequences
 WHERE tenant_id = app.current_tenant_id()
 ORDER BY doc_type, scope_type`

const InsertSequence = `
INSERT INTO org.document_sequences (tenant_id, scope_type, scope_id, doc_type, prefix, suffix,
                                    padding, next_value, reset_policy, timezone, max_value)
VALUES (app.current_tenant_id(), ?, ?, ?, ?, ?,
        COALESCE(NULLIF(?, 0), 8), COALESCE(NULLIF(?, 0), 1), COALESCE(NULLIF(?, ''), 'never'),
        COALESCE(NULLIF(?, ''), 'UTC'), ?)
RETURNING ` + sequenceCols

// Row lock in the caller's transaction serialises issuance: gapless as long
// as the number is issued in the same transaction as the document.
const NextDocumentNumber = `SELECT org.next_document_number(?)`

const ReserveSequenceBlock = `
SELECT id, sequence_id, terminal_id, range_start, range_end, last_used, status, issued_at
  FROM org.reserve_sequence_block(?, ?, ?)`

const ListBlocksForTerminal = `
SELECT id, sequence_id, terminal_id, range_start, range_end, last_used, status, issued_at
  FROM org.sequence_blocks
 WHERE tenant_id = app.current_tenant_id() AND terminal_id = ?
   AND (?::text IS NULL OR status = ?)
 ORDER BY range_start`

// Sales invoice + return sequences for a new terminal (00022).
const EnsureTerminalSequences = `SELECT org.ensure_terminal_sequences(?)`
