// Package script: audit SQL (read-only; rows are written by app.tg_audit).
package script

// occurred_at bounds prune partitions.
const ListLog = `
SELECT id, occurred_at, actor_user_id, actor_api_client_id, ip, terminal_id, request_id, action,
       entity_type, entity_id, before, after
  FROM audit.audit_log
 WHERE tenant_id = app.current_tenant_id()
   AND occurred_at >= COALESCE(?::date, current_date - 30) AND occurred_at < COALESCE(?::date, current_date) + 1
   AND (?::text IS NULL OR entity_type = ?) AND (?::uuid IS NULL OR entity_id = ?)
   AND (?::uuid IS NULL OR actor_user_id = ?) AND (?::text IS NULL OR request_id = ?)
 ORDER BY occurred_at DESC, id DESC LIMIT ? OFFSET ?`

const ListEvents = `
SELECT occurred_at, event, actor_user_id, location_id, terminal_id, doc_type, doc_id, doc_no, amount, reason
  FROM audit.v_business_events
 WHERE tenant_id = app.current_tenant_id()
   AND occurred_at >= COALESCE(?::date, current_date - 30) AND occurred_at < COALESCE(?::date, current_date) + 1
   AND (?::text IS NULL OR event = ?) AND (?::uuid IS NULL OR location_id = ?)
 ORDER BY occurred_at DESC LIMIT ? OFFSET ?`
