-- +goose Up
-- =============================================================================
-- 00001 FOUNDATION
-- Extensions, domain schemas, session-context helpers, shared triggers and the
-- app.register_table() helper that every tenant-owned table is passed through.
-- Requires PostgreSQL 18+ (native uuidv7()).
-- =============================================================================

CREATE EXTENSION IF NOT EXISTS ltree;       -- org & category hierarchies
CREATE EXTENSION IF NOT EXISTS citext;      -- case-insensitive codes / emails
CREATE EXTENSION IF NOT EXISTS btree_gist;  -- EXCLUDE constraints on date ranges
CREATE EXTENSION IF NOT EXISTS pgcrypto;    -- digest() for key hashing helpers

-- Domain schemas created in this phase. Later phases add:
--   inventory, purchasing, sales, crm, integration, audit, fnb
CREATE SCHEMA IF NOT EXISTS app;       -- internal helpers (no business data)
CREATE SCHEMA IF NOT EXISTS ref;       -- global reference data (countries, currencies)
CREATE SCHEMA IF NOT EXISTS platform;  -- tenants, plans, modules, settings
CREATE SCHEMA IF NOT EXISTS org;       -- org hierarchy, legal entities, locations, terminals
CREATE SCHEMA IF NOT EXISTS iam;       -- users, memberships, roles, API clients
CREATE SCHEMA IF NOT EXISTS finance;   -- exchange rates
CREATE SCHEMA IF NOT EXISTS tax;       -- tax engine & fiscal profiles
CREATE SCHEMA IF NOT EXISTS catalog;   -- products, variants, UoM, modifiers, recipes
CREATE SCHEMA IF NOT EXISTS pricing;   -- price lists, promotions, discount types

-- Grants: app_user = API runtime (subject to RLS), app_readonly = reporting.
GRANT USAGE ON SCHEMA app, ref, platform, org, iam, finance, tax, catalog, pricing
  TO app_user, app_readonly, app_platform;

-- -----------------------------------------------------------------------------
-- Session context. The Go layer sets these with SET LOCAL at the start of every
-- transaction (safe with PgBouncer transaction pooling):
--   SET LOCAL app.tenant_id    = '<uuid>';
--   SET LOCAL app.user_id      = '<uuid>';           -- optional (audit columns)
--   SET LOCAL app.location_ids = '{uuid,uuid}' | '*'; -- org scope (phase 3 RLS)
-- Unset tenant => current_tenant_id() IS NULL => RLS shows nothing (fail closed).
-- -----------------------------------------------------------------------------
-- +goose StatementBegin
CREATE FUNCTION app.current_tenant_id() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT NULLIF(current_setting('app.tenant_id', true), '')::uuid
$$;

CREATE FUNCTION app.current_user_id() RETURNS uuid
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT NULLIF(current_setting('app.user_id', true), '')::uuid
$$;

-- TRUE when the caller may see every location of the tenant (HQ / admin).
CREATE FUNCTION app.location_scope_is_all() RETURNS boolean
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT COALESCE(current_setting('app.location_ids', true), '') = '*'
$$;

-- Locations the caller may see. Empty array when unset (fail closed).
CREATE FUNCTION app.current_location_ids() RETURNS uuid[]
LANGUAGE sql STABLE PARALLEL SAFE AS $$
  SELECT CASE
    WHEN COALESCE(current_setting('app.location_ids', true), '') IN ('', '*')
      THEN '{}'::uuid[]
    ELSE current_setting('app.location_ids', true)::uuid[]
  END
$$;
-- +goose StatementEnd

-- -----------------------------------------------------------------------------
-- Change sequence for offline/incremental sync. Master-data rows carry
-- change_seq; terminals pull "WHERE change_seq > :cursor". A sequence is
-- non-transactional, so a lower value can commit after a higher one: clients
-- must re-pull with an overlap window (see README §Sync).
-- -----------------------------------------------------------------------------
CREATE SEQUENCE app.change_seq AS bigint;
GRANT USAGE ON SEQUENCE app.change_seq TO app_user;

-- +goose StatementBegin
-- BEFORE UPDATE: maintain updated_at / updated_by / version (optimistic lock).
CREATE FUNCTION app.tg_touch_row() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at := now();
  NEW.updated_by := COALESCE(app.current_user_id(), NEW.updated_by);
  NEW.version    := OLD.version + 1;
  RETURN NEW;
END $$;

-- BEFORE INSERT OR UPDATE: stamp change_seq for sync.
CREATE FUNCTION app.tg_bump_change_seq() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.change_seq := nextval('app.change_seq');
  RETURN NEW;
END $$;

-- Generic ltree path maintenance for adjacency-list trees that have
-- (tenant_id, id, parent_id, path). Label = uuid without hyphens.
CREATE FUNCTION app.tg_tree_path() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  v_parent_path ltree;
BEGIN
  IF NEW.parent_id IS NULL THEN
    NEW.path := text2ltree(replace(NEW.id::text, '-', ''));
  ELSE
    EXECUTE format('SELECT path FROM %I.%I WHERE tenant_id = $1 AND id = $2',
                   TG_TABLE_SCHEMA, TG_TABLE_NAME)
      INTO v_parent_path USING NEW.tenant_id, NEW.parent_id;
    IF v_parent_path IS NULL THEN
      RAISE EXCEPTION '%.%: parent % not found', TG_TABLE_SCHEMA, TG_TABLE_NAME, NEW.parent_id;
    END IF;
    IF TG_OP = 'UPDATE' AND v_parent_path <@ OLD.path THEN
      RAISE EXCEPTION '%.%: cannot move a node under itself', TG_TABLE_SCHEMA, TG_TABLE_NAME;
    END IF;
    NEW.path := v_parent_path || text2ltree(replace(NEW.id::text, '-', ''));
  END IF;
  RETURN NEW;
END $$;

-- AFTER UPDATE OF parent_id: re-root the whole subtree in one statement.
CREATE FUNCTION app.tg_tree_cascade() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.path IS DISTINCT FROM OLD.path THEN
    EXECUTE format(
      'UPDATE %I.%I SET path = $1 || subpath(path, nlevel($2))
        WHERE tenant_id = $3 AND path <@ $2 AND id <> $4',
      TG_TABLE_SCHEMA, TG_TABLE_NAME)
    USING NEW.path, OLD.path, NEW.tenant_id, NEW.id;
  END IF;
  RETURN NULL;
END $$;

-- -----------------------------------------------------------------------------
-- app.register_table(tbl, p_rls)
-- Call once after creating every table. It:
--   * grants DML to app_user / app_platform and SELECT to app_readonly
--   * when p_rls: enables RLS with the tenant isolation policy
--   * attaches tg_touch_row if the table has updated_at + version
--   * attaches tg_bump_change_seq if the table has change_seq
-- -----------------------------------------------------------------------------
CREATE FUNCTION app.register_table(p_tbl regclass, p_rls boolean DEFAULT true)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  v_schema text;
  v_table  text;
  v_has    text[];
BEGIN
  SELECT n.nspname, c.relname INTO v_schema, v_table
    FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
   WHERE c.oid = p_tbl;

  SELECT array_agg(attname::text) INTO v_has
    FROM pg_attribute WHERE attrelid = p_tbl AND attnum > 0 AND NOT attisdropped;

  EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %s TO app_user, app_platform', p_tbl);
  EXECUTE format('GRANT SELECT ON %s TO app_readonly', p_tbl);

  IF p_rls THEN
    IF NOT ('tenant_id' = ANY (v_has)) THEN
      RAISE EXCEPTION 'register_table: % has no tenant_id column', p_tbl;
    END IF;
    EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', p_tbl);
    EXECUTE format(
      'CREATE POLICY tenant_isolation ON %s
         USING (tenant_id = app.current_tenant_id())
         WITH CHECK (tenant_id = app.current_tenant_id())', p_tbl);
  END IF;

  IF 'updated_at' = ANY (v_has) AND 'version' = ANY (v_has) AND 'updated_by' = ANY (v_has) THEN
    EXECUTE format('CREATE TRIGGER trg_touch_row BEFORE UPDATE ON %s
                    FOR EACH ROW EXECUTE FUNCTION app.tg_touch_row()', p_tbl);
  END IF;

  IF 'change_seq' = ANY (v_has) THEN
    EXECUTE format('CREATE TRIGGER trg_change_seq BEFORE INSERT OR UPDATE ON %s
                    FOR EACH ROW EXECUTE FUNCTION app.tg_bump_change_seq()', p_tbl);
  END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS pricing, catalog, tax, finance, iam, org, platform, ref CASCADE;
DROP SCHEMA IF EXISTS app CASCADE;
-- Extensions are left installed intentionally (shared with other DBs/tools).
