-- +goose Up
-- =============================================================================
-- 00003 ORG — hierarchy, legal entities, locations, terminals, policies,
--             document numbering (gapless + offline blocks)
-- =============================================================================

-- -------------------------------------------------------------- org_units --
-- Unlimited-depth tree per tenant. Every legal entity and every location is
-- also a node, so ownership, policies, role scopes and price assignments all
-- attach to the same tree.
CREATE TABLE org.org_units (
  tenant_id       uuid         NOT NULL REFERENCES platform.tenants (id),
  id              uuid         NOT NULL DEFAULT uuidv7(),
  parent_id       uuid,
  unit_type       text         NOT NULL
                  CHECK (unit_type IN ('root','brand','division','region','area',
                                       'legal_entity','group','location')),
  code            citext       NOT NULL,
  name            text         NOT NULL,
  path            ltree        NOT NULL,                     -- set by trigger; callers omit it
  depth           integer      GENERATED ALWAYS AS (nlevel(path)) STORED,
  ownership_type  text         CHECK (ownership_type IN ('corporate','franchise','licensed','partner')),
  status          text         NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active','inactive','archived')),
  attributes      jsonb        NOT NULL DEFAULT '{}',
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  change_seq      bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  FOREIGN KEY (tenant_id, parent_id) REFERENCES org.org_units (tenant_id, id),
  CHECK ((unit_type = 'root') = (parent_id IS NULL))
);
CREATE UNIQUE INDEX uq_org_units_one_root ON org.org_units (tenant_id) WHERE parent_id IS NULL;
CREATE INDEX ix_org_units_parent ON org.org_units (tenant_id, parent_id);
CREATE INDEX ix_org_units_path   ON org.org_units USING gist (path);

CREATE TRIGGER trg_tree_path BEFORE INSERT OR UPDATE OF parent_id ON org.org_units
  FOR EACH ROW EXECUTE FUNCTION app.tg_tree_path();
CREATE TRIGGER trg_tree_cascade AFTER UPDATE OF parent_id ON org.org_units
  FOR EACH ROW EXECUTE FUNCTION app.tg_tree_cascade();

-- +goose StatementBegin
-- Locations are leaves: nothing may be parented under a 'location' node.
CREATE FUNCTION org.tg_org_unit_parent_rules() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.parent_id IS NOT NULL AND EXISTS (
       SELECT 1 FROM org.org_units p
        WHERE p.tenant_id = NEW.tenant_id AND p.id = NEW.parent_id
          AND p.unit_type = 'location') THEN
    RAISE EXCEPTION 'org_units: a location node cannot have children';
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER trg_parent_rules BEFORE INSERT OR UPDATE OF parent_id ON org.org_units
  FOR EACH ROW EXECUTE FUNCTION org.tg_org_unit_parent_rules();

SELECT app.register_table('org.org_units');

-- +goose StatementBegin
-- Helpers used by policy / pricing / assortment resolution.
CREATE FUNCTION org.ancestors_of(p_org_unit_id uuid)
RETURNS TABLE (org_unit_id uuid, depth integer, unit_type text)
LANGUAGE sql STABLE AS $$
  SELECT a.id, a.depth, a.unit_type
    FROM org.org_units n
    JOIN org.org_units a ON a.tenant_id = n.tenant_id AND a.path @> n.path
   WHERE n.tenant_id = app.current_tenant_id() AND n.id = p_org_unit_id
$$;

CREATE FUNCTION org.is_ancestor_or_self(p_ancestor uuid, p_node uuid)
RETURNS boolean LANGUAGE sql STABLE AS $$
  SELECT EXISTS (
    SELECT 1 FROM org.org_units a, org.org_units n
     WHERE a.tenant_id = app.current_tenant_id() AND n.tenant_id = a.tenant_id
       AND a.id = p_ancestor AND n.id = p_node AND a.path @> n.path)
$$;
-- +goose StatementEnd

-- --------------------------------------------------------- legal_entities --
CREATE TABLE org.legal_entities (
  tenant_id            uuid         NOT NULL,
  id                   uuid         NOT NULL DEFAULT uuidv7(),
  org_unit_id          uuid         NOT NULL,
  registered_name      text         NOT NULL,
  trade_name           text,
  tax_id               text,                                -- TIN / GST / NPWP ...
  is_vat_registered    boolean      NOT NULL DEFAULT true,
  country_code         char(2)      NOT NULL REFERENCES ref.countries (code),
  functional_currency  char(3)      NOT NULL REFERENCES ref.currencies (code),
  fiscal_profile_id    uuid,                                -- FK added in 00005
  address              jsonb        NOT NULL DEFAULT '{}',
  status               text         NOT NULL DEFAULT 'active'
                       CHECK (status IN ('active','inactive','archived')),
  created_at           timestamptz  NOT NULL DEFAULT now(),
  updated_at           timestamptz  NOT NULL DEFAULT now(),
  created_by           uuid         DEFAULT app.current_user_id(),
  updated_by           uuid,
  version              integer      NOT NULL DEFAULT 1,
  change_seq           bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, org_unit_id),
  FOREIGN KEY (tenant_id, org_unit_id) REFERENCES org.org_units (tenant_id, id)
);
SELECT app.register_table('org.legal_entities');

-- --------------------------------------------------------------- locations --
CREATE TABLE org.locations (
  tenant_id          uuid         NOT NULL,
  id                 uuid         NOT NULL DEFAULT uuidv7(),
  org_unit_id        uuid         NOT NULL,
  legal_entity_id    uuid         NOT NULL,                 -- derived by trigger
  code               citext       NOT NULL,
  name               text         NOT NULL,
  location_type      text         NOT NULL
                     CHECK (location_type IN ('store','warehouse','commissary',
                                              'virtual_transit','virtual_damaged','virtual_quarantine')),
  timezone           text         NOT NULL,                 -- IANA; drives business_date
  currency_code      char(3)      NOT NULL REFERENCES ref.currencies (code),
  tax_jurisdiction_id uuid,                                 -- FK added in 00005
  is_sellable        boolean      NOT NULL DEFAULT true,
  is_stock_holding   boolean      NOT NULL DEFAULT true,
  address            jsonb        NOT NULL DEFAULT '{}',
  latitude           numeric(9,6),
  longitude          numeric(9,6),
  opened_on          date,
  closed_on          date,
  status             text         NOT NULL DEFAULT 'active'
                     CHECK (status IN ('planned','active','temporarily_closed','closed')),
  created_at         timestamptz  NOT NULL DEFAULT now(),
  updated_at         timestamptz  NOT NULL DEFAULT now(),
  created_by         uuid         DEFAULT app.current_user_id(),
  updated_by         uuid,
  version            integer      NOT NULL DEFAULT 1,
  change_seq         bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code),
  UNIQUE (tenant_id, org_unit_id),
  FOREIGN KEY (tenant_id, org_unit_id)     REFERENCES org.org_units (tenant_id, id),
  FOREIGN KEY (tenant_id, legal_entity_id) REFERENCES org.legal_entities (tenant_id, id),
  CHECK (closed_on IS NULL OR opened_on IS NULL OR closed_on >= opened_on)
);
CREATE INDEX ix_locations_legal_entity ON org.locations (tenant_id, legal_entity_id);

-- +goose StatementBegin
-- Validates node types and derives legal_entity_id from the nearest ancestor
-- legal_entity node (single source of truth = the tree).
CREATE FUNCTION org.tg_location_derive() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  v_type text;
  v_le   uuid;
BEGIN
  SELECT unit_type INTO v_type FROM org.org_units
   WHERE tenant_id = NEW.tenant_id AND id = NEW.org_unit_id;
  IF v_type IS DISTINCT FROM 'location' THEN
    RAISE EXCEPTION 'locations: org_unit % must be of type location', NEW.org_unit_id;
  END IF;

  SELECT le.id INTO v_le
    FROM org.org_units n
    JOIN org.org_units a  ON a.tenant_id = n.tenant_id AND a.path @> n.path
                         AND a.unit_type = 'legal_entity'
    JOIN org.legal_entities le ON le.tenant_id = a.tenant_id AND le.org_unit_id = a.id
   WHERE n.tenant_id = NEW.tenant_id AND n.id = NEW.org_unit_id
   ORDER BY a.depth DESC
   LIMIT 1;
  IF v_le IS NULL THEN
    RAISE EXCEPTION 'locations: no legal_entity ancestor for org_unit %', NEW.org_unit_id;
  END IF;
  NEW.legal_entity_id := v_le;
  RETURN NEW;
END $$;

CREATE FUNCTION org.tg_legal_entity_type() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM org.org_units
                  WHERE tenant_id = NEW.tenant_id AND id = NEW.org_unit_id
                    AND unit_type = 'legal_entity') THEN
    RAISE EXCEPTION 'legal_entities: org_unit % must be of type legal_entity', NEW.org_unit_id;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd

-- NOT NULL is checked after BEFORE triggers, so callers may omit legal_entity_id.
CREATE TRIGGER trg_location_derive BEFORE INSERT OR UPDATE OF org_unit_id ON org.locations
  FOR EACH ROW EXECUTE FUNCTION org.tg_location_derive();
CREATE TRIGGER trg_legal_entity_type BEFORE INSERT OR UPDATE OF org_unit_id ON org.legal_entities
  FOR EACH ROW EXECUTE FUNCTION org.tg_legal_entity_type();
SELECT app.register_table('org.locations');

-- --------------------------------------------------------------- terminals --
CREATE TABLE org.terminals (
  tenant_id           uuid         NOT NULL,
  id                  uuid         NOT NULL DEFAULT uuidv7(),
  location_id         uuid         NOT NULL,
  code                citext       NOT NULL,                -- "POS-01"
  name                text         NOT NULL,
  terminal_type       text         NOT NULL DEFAULT 'pos'
                      CHECK (terminal_type IN ('pos','kiosk','handheld','kds','self_checkout')),
  device_fingerprint  text,
  serial_no           text,
  fiscal_permit_no    text,                                 -- PH: BIR PTU no.
  fiscal_machine_id   text,                                 -- PH: MIN
  status              text         NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending','active','suspended','retired')),
  app_version         text,
  last_seen_at        timestamptz,
  last_sync_at        timestamptz,
  settings            jsonb        NOT NULL DEFAULT '{}',
  created_at          timestamptz  NOT NULL DEFAULT now(),
  updated_at          timestamptz  NOT NULL DEFAULT now(),
  created_by          uuid         DEFAULT app.current_user_id(),
  updated_by          uuid,
  version             integer      NOT NULL DEFAULT 1,
  change_seq          bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, location_id, code),
  FOREIGN KEY (tenant_id, location_id) REFERENCES org.locations (tenant_id, id)
);
SELECT app.register_table('org.terminals');

-- ------------------------------------------------------------ org_policies --
-- What DESCENDANTS of a node may do with master data. A policy on node N
-- governs every node below N (not N itself). Policies combine down the path
-- with "strictest wins": a franchisee can tighten but never loosen what HQ set.
--   resource examples: 'catalog.product', 'catalog.assortment', 'pricing.price',
--                      'pricing.promotion', 'purchasing.supplier'
CREATE TABLE org.org_policies (
  tenant_id           uuid         NOT NULL,
  id                  uuid         NOT NULL DEFAULT uuidv7(),
  org_unit_id         uuid         NOT NULL,
  resource            text         NOT NULL CHECK (resource ~ '^[a-z_]+\.[a-z_]+$'),
  allow_override      boolean      NOT NULL DEFAULT true,   -- may descendants override inherited records?
  allow_local_create  boolean      NOT NULL DEFAULT true,   -- may descendants create their own?
  locked_fields       text[]       NOT NULL DEFAULT '{}',   -- fields descendants may not override
  notes               text,
  created_at          timestamptz  NOT NULL DEFAULT now(),
  updated_at          timestamptz  NOT NULL DEFAULT now(),
  created_by          uuid         DEFAULT app.current_user_id(),
  updated_by          uuid,
  version             integer      NOT NULL DEFAULT 1,
  change_seq          bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, org_unit_id, resource),
  FOREIGN KEY (tenant_id, org_unit_id) REFERENCES org.org_units (tenant_id, id)
);
SELECT app.register_table('org.org_policies');

-- +goose StatementBegin
-- Effective policy at a node = combination of policies on its STRICT ancestors.
-- No policy anywhere => fully open. lock_depth / lock_org_unit_id = the
-- shallowest ancestor that disabled overrides (price resolution ignores
-- assignments below that level).
CREATE FUNCTION org.effective_policy(p_org_unit_id uuid, p_resource text)
RETURNS TABLE (allow_override boolean, allow_local_create boolean,
               locked_fields text[], lock_org_unit_id uuid, lock_depth integer)
LANGUAGE sql STABLE AS $$
  WITH node AS (
    SELECT path FROM org.org_units
     WHERE tenant_id = app.current_tenant_id() AND id = p_org_unit_id),
  pol AS (
    SELECT p.*, a.depth
      FROM node
      JOIN org.org_units a ON a.tenant_id = app.current_tenant_id()
                          AND a.path @> node.path AND a.path <> node.path
      JOIN org.org_policies p ON p.tenant_id = a.tenant_id AND p.org_unit_id = a.id
                             AND p.resource = p_resource)
  SELECT COALESCE(bool_and(pol.allow_override), true),
         COALESCE(bool_and(pol.allow_local_create), true),
         COALESCE((SELECT array_agg(DISTINCT f ORDER BY f)
                     FROM pol p2, unnest(p2.locked_fields) f), '{}'),
         (SELECT p3.org_unit_id FROM pol p3 WHERE NOT p3.allow_override
           ORDER BY p3.depth LIMIT 1),
         (SELECT min(p4.depth) FROM pol p4 WHERE NOT p4.allow_override)
    FROM pol
$$;

-- Generic guard trigger for owned master data.
--   TG_ARGV[0] = resource (e.g. 'catalog.product')
--   TG_ARGV[1] = 'create'   -> row owned by a node requires allow_local_create
--                'override' -> row attached to a node requires allow_override
--                              and must not set locked fields
--   TG_ARGV[2] = name of the org-unit column (default 'owner_org_unit_id')
CREATE FUNCTION org.tg_enforce_policy() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  v_col  text := COALESCE(TG_ARGV[2], 'owner_org_unit_id');
  v_node uuid := (to_jsonb(NEW) ->> v_col)::uuid;
  v_pol  record;
  v_f    text;
BEGIN
  SELECT * INTO v_pol FROM org.effective_policy(v_node, TG_ARGV[0]);
  IF TG_ARGV[1] = 'create' AND NOT v_pol.allow_local_create THEN
    RAISE EXCEPTION 'policy %: local create not allowed at org unit %', TG_ARGV[0], v_node
      USING ERRCODE = 'insufficient_privilege';
  END IF;
  IF TG_ARGV[1] = 'override' THEN
    IF NOT v_pol.allow_override THEN
      RAISE EXCEPTION 'policy %: overrides locked above org unit %', TG_ARGV[0], v_node
        USING ERRCODE = 'insufficient_privilege';
    END IF;
    FOREACH v_f IN ARRAY v_pol.locked_fields LOOP
      IF to_jsonb(NEW) ? v_f AND jsonb_typeof(to_jsonb(NEW) -> v_f) <> 'null' THEN
        RAISE EXCEPTION 'policy %: field % is locked above org unit %', TG_ARGV[0], v_f, v_node
          USING ERRCODE = 'insufficient_privilege';
      END IF;
    END LOOP;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd

-- ------------------------------------------------------ document numbering --
-- Gapless, per-scope numbering (receipts / invoices / POs / GRNs ...).
-- Postgres SEQUENCEs are NOT used here because they can leave gaps.
CREATE TABLE org.document_sequences (
  tenant_id       uuid         NOT NULL,
  id              uuid         NOT NULL DEFAULT uuidv7(),
  scope_type      text         NOT NULL CHECK (scope_type IN ('tenant','legal_entity','location','terminal')),
  scope_id        uuid,                                       -- NULL when scope_type = 'tenant'
  doc_type        text         NOT NULL,                      -- 'sales_invoice','refund','po','grn','transfer' ...
  prefix          text         NOT NULL DEFAULT '',
  suffix          text         NOT NULL DEFAULT '',
  padding         smallint     NOT NULL DEFAULT 8 CHECK (padding BETWEEN 1 AND 20),
  next_value      bigint       NOT NULL DEFAULT 1 CHECK (next_value > 0),
  reset_policy    text         NOT NULL DEFAULT 'never'
                  CHECK (reset_policy IN ('never','yearly','monthly','daily')),
  timezone        text         NOT NULL DEFAULT 'UTC',        -- for period resets
  current_period  text,
  max_value       bigint,                                     -- e.g. BIR-registered range end
  created_at      timestamptz  NOT NULL DEFAULT now(),
  updated_at      timestamptz  NOT NULL DEFAULT now(),
  created_by      uuid         DEFAULT app.current_user_id(),
  updated_by      uuid,
  version         integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  CHECK ((scope_type = 'tenant') = (scope_id IS NULL))
);
ALTER TABLE org.document_sequences ADD CONSTRAINT uq_document_sequences_scope
  UNIQUE NULLS NOT DISTINCT (tenant_id, scope_type, scope_id, doc_type);
SELECT app.register_table('org.document_sequences');

-- Number ranges pre-reserved by a terminal so it can issue receipts offline.
CREATE TABLE org.sequence_blocks (
  tenant_id      uuid         NOT NULL,
  id             uuid         NOT NULL DEFAULT uuidv7(),
  sequence_id    uuid         NOT NULL,
  terminal_id    uuid         NOT NULL,
  range_start    bigint       NOT NULL,
  range_end      bigint       NOT NULL,
  last_used      bigint,                                      -- reported back by the terminal on sync
  status         text         NOT NULL DEFAULT 'active'
                 CHECK (status IN ('active','exhausted','void')),
  issued_at      timestamptz  NOT NULL DEFAULT now(),
  closed_at      timestamptz,
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer      NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, sequence_id) REFERENCES org.document_sequences (tenant_id, id),
  FOREIGN KEY (tenant_id, terminal_id) REFERENCES org.terminals (tenant_id, id),
  CHECK (range_end >= range_start),
  CHECK (last_used IS NULL OR last_used BETWEEN range_start AND range_end)
);
CREATE INDEX ix_sequence_blocks_terminal ON org.sequence_blocks (tenant_id, terminal_id, status);
-- No two blocks of the same sequence may overlap.
ALTER TABLE org.sequence_blocks ADD CONSTRAINT ex_sequence_blocks_no_overlap
  EXCLUDE USING gist (tenant_id WITH =, sequence_id WITH =,
                      int8range(range_start, range_end, '[]') WITH &&);
SELECT app.register_table('org.sequence_blocks');

-- +goose StatementBegin
CREATE FUNCTION org.seq_period(p_policy text, p_tz text) RETURNS text
LANGUAGE sql STABLE AS $$
  SELECT CASE p_policy
    WHEN 'yearly'  THEN to_char(now() AT TIME ZONE p_tz, 'YYYY')
    WHEN 'monthly' THEN to_char(now() AT TIME ZONE p_tz, 'YYYYMM')
    WHEN 'daily'   THEN to_char(now() AT TIME ZONE p_tz, 'YYYYMMDD')
    ELSE NULL END
$$;

-- Online issuance: row lock on the sequence serialises callers => gapless as
-- long as the caller's transaction commits (issue inside the same txn as the doc).
CREATE FUNCTION org.next_document_number(p_sequence_id uuid)
RETURNS text LANGUAGE plpgsql AS $$
DECLARE
  r org.document_sequences%ROWTYPE;
BEGIN
  UPDATE org.document_sequences s
     SET next_value = CASE
                        WHEN s.reset_policy <> 'never'
                         AND s.current_period IS DISTINCT FROM org.seq_period(s.reset_policy, s.timezone)
                        THEN 2 ELSE s.next_value + 1 END,
         current_period = org.seq_period(s.reset_policy, s.timezone)
   WHERE s.tenant_id = app.current_tenant_id() AND s.id = p_sequence_id
  RETURNING s.* INTO r;

  IF NOT FOUND THEN
    RAISE EXCEPTION 'document sequence % not found', p_sequence_id;
  END IF;
  IF r.max_value IS NOT NULL AND r.next_value - 1 > r.max_value THEN
    RAISE EXCEPTION 'document sequence % exhausted (max %)', p_sequence_id, r.max_value;
  END IF;
  RETURN r.prefix || lpad((r.next_value - 1)::text, r.padding, '0') || r.suffix;
END $$;

-- Offline issuance: hand a terminal a contiguous block. Only valid for
-- reset_policy = 'never' sequences (receipts must not reset mid-block).
CREATE FUNCTION org.reserve_sequence_block(p_sequence_id uuid, p_terminal_id uuid, p_size integer)
RETURNS org.sequence_blocks LANGUAGE plpgsql AS $$
DECLARE
  v_start bigint;
  v_max   bigint;
  v_policy text;
  b org.sequence_blocks%ROWTYPE;
BEGIN
  IF p_size <= 0 THEN RAISE EXCEPTION 'block size must be positive'; END IF;

  UPDATE org.document_sequences s
     SET next_value = s.next_value + p_size
   WHERE s.tenant_id = app.current_tenant_id() AND s.id = p_sequence_id
  RETURNING s.next_value - p_size, s.max_value, s.reset_policy INTO v_start, v_max, v_policy;

  IF v_start IS NULL THEN RAISE EXCEPTION 'document sequence % not found', p_sequence_id; END IF;
  IF v_policy <> 'never' THEN RAISE EXCEPTION 'blocks require reset_policy = never'; END IF;
  IF v_max IS NOT NULL AND v_start + p_size - 1 > v_max THEN
    RAISE EXCEPTION 'document sequence % exhausted (max %)', p_sequence_id, v_max;
  END IF;

  INSERT INTO org.sequence_blocks (tenant_id, sequence_id, terminal_id, range_start, range_end)
  VALUES (app.current_tenant_id(), p_sequence_id, p_terminal_id, v_start, v_start + p_size - 1)
  RETURNING * INTO b;
  RETURN b;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS org.reserve_sequence_block(uuid, uuid, integer);
DROP FUNCTION IF EXISTS org.next_document_number(uuid);
DROP FUNCTION IF EXISTS org.seq_period(text, text);
DROP TABLE IF EXISTS org.sequence_blocks, org.document_sequences CASCADE;
DROP FUNCTION IF EXISTS org.tg_enforce_policy();
DROP FUNCTION IF EXISTS org.effective_policy(uuid, text);
DROP TABLE IF EXISTS org.org_policies, org.terminals, org.locations, org.legal_entities CASCADE;
DROP FUNCTION IF EXISTS org.tg_location_derive(), org.tg_legal_entity_type();
DROP FUNCTION IF EXISTS org.is_ancestor_or_self(uuid, uuid), org.ancestors_of(uuid);
DROP TABLE IF EXISTS org.org_units CASCADE;
DROP FUNCTION IF EXISTS org.tg_org_unit_parent_rules();
