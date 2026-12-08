-- +goose Up
-- =============================================================================
-- 00017 LOYALTY + STORED VALUE
--   crm.loyalty_*         programs, accounts, append-only points ledger
--   sales.stored_value_*  gift cards / store credit, append-only ledger
-- Both plug into sales by replacing the 00014 hooks:
--   sales.hook_after_sale            earn / reverse points, reverse redemptions on void
--   sales.hook_capture_stored_value  redeem gift card, store credit, points; refund to credit
-- =============================================================================

-- ------------------------------------------------------------------ loyalty --
CREATE TABLE crm.loyalty_programs (
  tenant_id      uuid         NOT NULL REFERENCES platform.tenants (id),
  id             uuid         NOT NULL DEFAULT uuidv7(),
  code           citext       NOT NULL,
  name           text         NOT NULL,
  currency_code  char(3)      NOT NULL REFERENCES ref.currencies (code),
  -- earn: points_per_unit for every unit_amount spent (after loyalty-point tenders)
  earn_rules     jsonb        NOT NULL DEFAULT '{"unit_amount": 100, "points_per_unit": 1}',
  -- burn: currency value of one point; minimum points per redemption
  burn_rules     jsonb        NOT NULL DEFAULT '{"point_value": 1, "min_points": 0}',
  expiry_months  integer      CHECK (expiry_months IS NULL OR expiry_months > 0),
  auto_enroll    boolean      NOT NULL DEFAULT true,
  is_default     boolean      NOT NULL DEFAULT false,
  status         text         NOT NULL DEFAULT 'active' CHECK (status IN ('active','paused','archived')),
  created_at     timestamptz  NOT NULL DEFAULT now(),
  updated_at     timestamptz  NOT NULL DEFAULT now(),
  created_by     uuid         DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer      NOT NULL DEFAULT 1,
  change_seq     bigint       NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, code)
);
CREATE UNIQUE INDEX uq_loyalty_default ON crm.loyalty_programs (tenant_id) WHERE is_default;
SELECT app.register_table('crm.loyalty_programs');

CREATE TABLE crm.loyalty_accounts (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  program_id       uuid           NOT NULL,
  customer_id      uuid           NOT NULL,
  points_balance   numeric(18,4)  NOT NULL DEFAULT 0 CHECK (points_balance >= 0),   -- projection of the ledger
  lifetime_earned  numeric(18,4)  NOT NULL DEFAULT 0,
  status           text           NOT NULL DEFAULT 'active' CHECK (status IN ('active','frozen','closed')),
  enrolled_at      timestamptz    NOT NULL DEFAULT now(),
  created_at       timestamptz    NOT NULL DEFAULT now(),
  updated_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  updated_by       uuid,
  version          integer        NOT NULL DEFAULT 1,
  change_seq       bigint         NOT NULL DEFAULT 0,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, program_id, customer_id),
  FOREIGN KEY (tenant_id, program_id)  REFERENCES crm.loyalty_programs (tenant_id, id),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES crm.customers (tenant_id, id)
);
SELECT app.register_table('crm.loyalty_accounts');

CREATE TABLE crm.loyalty_ledger (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  account_id       uuid           NOT NULL,
  entry_type       text           NOT NULL CHECK (entry_type IN ('earn','redeem','expire','adjust','reverse')),
  points           numeric(18,4)  NOT NULL CHECK (points <> 0),
  business_date    date           NOT NULL DEFAULT current_date,
  expires_at       timestamptz,                                  -- earn entries
  source_doc_type  text,
  source_doc_id    uuid,
  notes            text,
  created_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, account_id) REFERENCES crm.loyalty_accounts (tenant_id, id),
  CHECK ((entry_type = 'earn') = (points > 0) OR entry_type IN ('adjust','reverse'))
);
CREATE INDEX ix_loyalty_ledger_account ON crm.loyalty_ledger (tenant_id, account_id, created_at);
CREATE INDEX ix_loyalty_ledger_source  ON crm.loyalty_ledger (tenant_id, source_doc_type, source_doc_id);
SELECT app.register_table('crm.loyalty_ledger');
REVOKE UPDATE, DELETE ON crm.loyalty_ledger FROM app_user, app_platform;

-- ------------------------------------------------------------- stored value --
CREATE TABLE sales.stored_value_accounts (
  tenant_id      uuid           NOT NULL,
  id             uuid           NOT NULL DEFAULT uuidv7(),
  account_no     citext         NOT NULL,                    -- printed card number / credit note no
  kind           text           NOT NULL CHECK (kind IN ('gift_card','store_credit')),
  customer_id    uuid,
  currency_code  char(3)        NOT NULL REFERENCES ref.currencies (code),
  balance        numeric(19,4)  NOT NULL DEFAULT 0 CHECK (balance >= 0),        -- projection of the ledger
  status         text           NOT NULL DEFAULT 'active' CHECK (status IN ('active','frozen','closed')),
  issued_at      timestamptz    NOT NULL DEFAULT now(),
  expires_at     timestamptz,
  pin_hash       text,
  created_at     timestamptz    NOT NULL DEFAULT now(),
  updated_at     timestamptz    NOT NULL DEFAULT now(),
  created_by     uuid           DEFAULT app.current_user_id(),
  updated_by     uuid,
  version        integer        NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, id),
  UNIQUE (tenant_id, account_no),
  FOREIGN KEY (tenant_id, customer_id) REFERENCES crm.customers (tenant_id, id)
);
SELECT app.register_table('sales.stored_value_accounts');

CREATE TABLE sales.stored_value_ledger (
  tenant_id        uuid           NOT NULL,
  id               uuid           NOT NULL DEFAULT uuidv7(),
  account_id       uuid           NOT NULL,
  entry_type       text           NOT NULL CHECK (entry_type IN ('issue','load','redeem','refund','adjust','expire','void')),
  amount           numeric(19,4)  NOT NULL CHECK (amount <> 0),
  business_date    date           NOT NULL DEFAULT current_date,
  source_doc_type  text,
  source_doc_id    uuid,
  notes            text,
  created_at       timestamptz    NOT NULL DEFAULT now(),
  created_by       uuid           DEFAULT app.current_user_id(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, account_id) REFERENCES sales.stored_value_accounts (tenant_id, id)
);
CREATE INDEX ix_sv_ledger_account ON sales.stored_value_ledger (tenant_id, account_id, created_at);
CREATE INDEX ix_sv_ledger_source  ON sales.stored_value_ledger (tenant_id, source_doc_type, source_doc_id);
SELECT app.register_table('sales.stored_value_ledger');
REVOKE UPDATE, DELETE ON sales.stored_value_ledger FROM app_user, app_platform;

INSERT INTO iam.permissions (code, module_code, description) VALUES
  ('loyalty.manage',      'loyalty',     'Manage loyalty programs and adjust points'),
  ('stored_value.manage', 'retail_core', 'Issue / load / adjust gift cards and store credit');

-- ---------------------------------------------------------------- functions --
-- +goose StatementBegin
-- Single write path for points. Balance never goes below zero.
CREATE FUNCTION crm.loyalty_post(p_account_id uuid, p_type text, p_points numeric, p_source_type text DEFAULT NULL,
                                 p_source_id uuid DEFAULT NULL, p_notes text DEFAULT NULL)
RETURNS crm.loyalty_ledger LANGUAGE plpgsql AS $$
DECLARE a crm.loyalty_accounts%ROWTYPE; p crm.loyalty_programs%ROWTYPE; e crm.loyalty_ledger%ROWTYPE;
BEGIN
  SELECT * INTO a FROM crm.loyalty_accounts WHERE tenant_id = app.current_tenant_id() AND id = p_account_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'loyalty account % not found', p_account_id; END IF;
  IF a.status <> 'active' AND p_points < 0 AND p_type = 'redeem' THEN RAISE EXCEPTION 'loyalty account is %', a.status; END IF;
  IF a.points_balance + p_points < 0 THEN
    RAISE EXCEPTION 'insufficient points: balance %, needed %', a.points_balance, -p_points;
  END IF;
  SELECT * INTO p FROM crm.loyalty_programs WHERE tenant_id = a.tenant_id AND id = a.program_id;
  INSERT INTO crm.loyalty_ledger (tenant_id, account_id, entry_type, points, expires_at, source_doc_type, source_doc_id, notes)
  VALUES (a.tenant_id, a.id, p_type, p_points,
          CASE WHEN p_type = 'earn' AND p.expiry_months IS NOT NULL THEN now() + make_interval(months => p.expiry_months) END,
          p_source_type, p_source_id, p_notes)
  RETURNING * INTO e;
  UPDATE crm.loyalty_accounts
     SET points_balance = points_balance + p_points,
         lifetime_earned = lifetime_earned + CASE WHEN p_type = 'earn' THEN p_points ELSE 0 END
   WHERE tenant_id = a.tenant_id AND id = a.id;
  RETURN e;
END $$;

-- Account of a customer in the default program (auto-enrolled when allowed).
CREATE FUNCTION crm.loyalty_account_for(p_customer_id uuid, p_enroll boolean DEFAULT true)
RETURNS crm.loyalty_accounts LANGUAGE plpgsql AS $$
DECLARE p crm.loyalty_programs%ROWTYPE; a crm.loyalty_accounts%ROWTYPE;
BEGIN
  SELECT * INTO p FROM crm.loyalty_programs WHERE tenant_id = app.current_tenant_id() AND is_default AND status = 'active';
  IF NOT FOUND OR p_customer_id IS NULL THEN RETURN NULL; END IF;
  SELECT * INTO a FROM crm.loyalty_accounts WHERE tenant_id = p.tenant_id AND program_id = p.id AND customer_id = p_customer_id;
  IF NOT FOUND AND p_enroll AND p.auto_enroll THEN
    INSERT INTO crm.loyalty_accounts (tenant_id, program_id, customer_id) VALUES (p.tenant_id, p.id, p_customer_id)
    ON CONFLICT DO NOTHING;
    SELECT * INTO a FROM crm.loyalty_accounts WHERE tenant_id = p.tenant_id AND program_id = p.id AND customer_id = p_customer_id;
  END IF;
  RETURN a;
END $$;

-- FIFO expiry: debits consume the oldest points first, so what has expired
-- and is still unspent = matured earnings - all debits so far.
CREATE FUNCTION crm.loyalty_expire(p_account_id uuid DEFAULT NULL) RETURNS integer LANGUAGE plpgsql AS $$
DECLARE r record; v_n integer := 0;
BEGIN
  FOR r IN
    SELECT a.id,
           COALESCE(sum(l.points) FILTER (WHERE l.entry_type = 'earn' AND l.expires_at <= now()), 0)
         + COALESCE(sum(l.points) FILTER (WHERE l.points < 0), 0) AS expirable
      FROM crm.loyalty_accounts a
      JOIN crm.loyalty_ledger l ON l.tenant_id = a.tenant_id AND l.account_id = a.id
     WHERE a.tenant_id = app.current_tenant_id() AND (p_account_id IS NULL OR a.id = p_account_id)
     GROUP BY a.id
  LOOP
    IF r.expirable > 0 THEN
      PERFORM crm.loyalty_post(r.id, 'expire', -least(r.expirable,
        (SELECT points_balance FROM crm.loyalty_accounts WHERE tenant_id = app.current_tenant_id() AND id = r.id)),
        'expiry', NULL, 'points expired');
      v_n := v_n + 1;
    END IF;
  END LOOP;
  RETURN v_n;
END $$;

CREATE FUNCTION crm.loyalty_on_sale_event(p_event text, p_sale_id uuid, p_business_date date, p_doc_id uuid)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
  s sales.sales%ROWTYPE; a crm.loyalty_accounts%ROWTYPE; p crm.loyalty_programs%ROWTYPE;
  v_eligible numeric; v_points numeric; e record; v_ratio numeric; v_earned numeric;
BEGIN
  SELECT * INTO s FROM sales.sales WHERE tenant_id = app.current_tenant_id() AND business_date = p_business_date AND id = p_sale_id;
  IF s.customer_id IS NULL THEN RETURN; END IF;
  -- earning needs the loyalty module; reversals always run (points may exist)
  IF p_event = 'sale.completed' AND NOT EXISTS (SELECT 1 FROM platform.tenant_features
       WHERE tenant_id = app.current_tenant_id() AND module_code = 'loyalty' AND is_enabled) THEN
    RETURN;
  END IF;
  a := crm.loyalty_account_for(s.customer_id, p_event = 'sale.completed');
  IF a.id IS NULL THEN RETURN; END IF;
  SELECT * INTO p FROM crm.loyalty_programs WHERE tenant_id = a.tenant_id AND id = a.program_id;

  IF p_event = 'sale.completed' THEN
    SELECT s.total - COALESCE(sum(sp.amount_local - sp.change_given) FILTER (WHERE sp.tender_kind = 'loyalty_points'), 0)
      INTO v_eligible FROM sales.sale_payments sp
     WHERE sp.tenant_id = s.tenant_id AND sp.business_date = s.business_date AND sp.sale_id = s.id;
    v_points := floor(COALESCE(v_eligible, s.total) / (p.earn_rules ->> 'unit_amount')::numeric)
                * (p.earn_rules ->> 'points_per_unit')::numeric;
    IF v_points > 0 AND a.status = 'active' THEN
      PERFORM crm.loyalty_post(a.id, 'earn', v_points, 'sale', s.id, s.doc_no);
    END IF;

  ELSIF p_event = 'sale.voided' THEN                      -- undo everything the sale did
    FOR e IN SELECT * FROM crm.loyalty_ledger
              WHERE tenant_id = a.tenant_id AND account_id = a.id AND source_doc_type = 'sale' AND source_doc_id = s.id
    LOOP
      PERFORM crm.loyalty_post(a.id, 'reverse',
        CASE WHEN e.points > 0 THEN -least(e.points, (SELECT points_balance FROM crm.loyalty_accounts
                                                       WHERE tenant_id = a.tenant_id AND id = a.id))
             ELSE -e.points END,
        'sale_void', s.id, 'void of ' || s.doc_no);
    END LOOP;

  ELSIF p_event = 'sale.returned' THEN                    -- take back earned points pro rata
    SELECT refund_total / NULLIF(s.total, 0) INTO v_ratio FROM sales.sale_returns
     WHERE tenant_id = s.tenant_id AND id = p_doc_id;
    SELECT COALESCE(sum(points), 0) INTO v_earned FROM crm.loyalty_ledger
     WHERE tenant_id = a.tenant_id AND account_id = a.id AND source_doc_type = 'sale' AND source_doc_id = s.id AND entry_type = 'earn';
    v_points := least(floor(v_earned * COALESCE(v_ratio, 0)),
                      (SELECT points_balance FROM crm.loyalty_accounts WHERE tenant_id = a.tenant_id AND id = a.id));
    IF v_points > 0 THEN
      PERFORM crm.loyalty_post(a.id, 'reverse', -v_points, 'sale_return', p_doc_id, 'return of ' || s.doc_no);
    END IF;
  END IF;
END $$;

-- Single write path for stored value. Balance never goes below zero.
CREATE FUNCTION sales.sv_post(p_account_id uuid, p_type text, p_amount numeric, p_source_type text DEFAULT NULL,
                              p_source_id uuid DEFAULT NULL, p_notes text DEFAULT NULL)
RETURNS sales.stored_value_ledger LANGUAGE plpgsql AS $$
DECLARE a sales.stored_value_accounts%ROWTYPE; e sales.stored_value_ledger%ROWTYPE;
BEGIN
  SELECT * INTO a FROM sales.stored_value_accounts WHERE tenant_id = app.current_tenant_id() AND id = p_account_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'stored value account not found'; END IF;
  IF p_type = 'redeem' THEN
    IF a.status <> 'active' THEN RAISE EXCEPTION '% % is %', a.kind, a.account_no, a.status; END IF;
    IF a.expires_at IS NOT NULL AND a.expires_at <= now() THEN RAISE EXCEPTION '% % has expired', a.kind, a.account_no; END IF;
  END IF;
  IF a.balance + p_amount < 0 THEN
    RAISE EXCEPTION 'insufficient % balance: %, needed %', a.kind, a.balance, -p_amount;
  END IF;
  INSERT INTO sales.stored_value_ledger (tenant_id, account_id, entry_type, amount, source_doc_type, source_doc_id, notes)
  VALUES (a.tenant_id, a.id, p_type, p_amount, p_source_type, p_source_id, p_notes) RETURNING * INTO e;
  UPDATE sales.stored_value_accounts SET balance = balance + p_amount WHERE tenant_id = a.tenant_id AND id = a.id;
  RETURN e;
END $$;

CREATE FUNCTION sales.issue_stored_value(p_kind text, p_currency char(3), p_amount numeric, p_customer_id uuid DEFAULT NULL,
                                         p_account_no text DEFAULT NULL, p_expires_at timestamptz DEFAULT NULL,
                                         p_source_type text DEFAULT NULL, p_source_id uuid DEFAULT NULL)
RETURNS sales.stored_value_accounts LANGUAGE plpgsql AS $$
DECLARE a sales.stored_value_accounts%ROWTYPE;
BEGIN
  INSERT INTO sales.stored_value_accounts (tenant_id, account_no, kind, customer_id, currency_code, expires_at)
  VALUES (app.current_tenant_id(),
          COALESCE(p_account_no, CASE p_kind WHEN 'gift_card' THEN 'GC' ELSE 'SC' END
                                 || upper(substr(replace(uuidv7()::text, '-', ''), 13, 14))),
          p_kind, p_customer_id, p_currency, p_expires_at)
  RETURNING * INTO a;
  IF COALESCE(p_amount, 0) > 0 THEN
    PERFORM sales.sv_post(a.id, 'issue', p_amount, p_source_type, p_source_id, 'issued');
  END IF;
  SELECT * INTO a FROM sales.stored_value_accounts WHERE tenant_id = a.tenant_id AND id = a.id;
  RETURN a;
END $$;

-- 00014 hook: tenders that draw on an account. Negative p_amount with a
-- 'refund_*' kind loads the account (refund to store credit / gift card).
CREATE OR REPLACE FUNCTION sales.hook_capture_stored_value(p_sale_id uuid, p_business_date date, p_payment_id uuid,
                                                           p_kind text, p_amount numeric, p_payment jsonb)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_acc uuid := (p_payment ->> 'stored_value_account_id')::uuid; s sales.sales%ROWTYPE; a crm.loyalty_accounts%ROWTYPE;
  p crm.loyalty_programs%ROWTYPE; v_points numeric; v_ccy char(3);
BEGIN
  IF p_kind IN ('gift_card','store_credit') THEN
    IF v_acc IS NULL THEN RAISE EXCEPTION '% payments need stored_value_account_id', p_kind; END IF;
    IF (SELECT kind FROM sales.stored_value_accounts WHERE tenant_id = app.current_tenant_id() AND id = v_acc) <> p_kind THEN
      RAISE EXCEPTION 'account is not a %', p_kind;
    END IF;
    PERFORM sales.sv_post(v_acc, 'redeem', -p_amount, 'sale', p_sale_id, NULL);
    RETURN v_acc;

  ELSIF p_kind = 'loyalty_points' THEN
    SELECT * INTO s FROM sales.sales WHERE tenant_id = app.current_tenant_id() AND business_date = p_business_date AND id = p_sale_id;
    a := crm.loyalty_account_for(s.customer_id, false);
    IF a.id IS NULL THEN RAISE EXCEPTION 'paying with points needs a customer with a loyalty account'; END IF;
    SELECT * INTO p FROM crm.loyalty_programs WHERE tenant_id = a.tenant_id AND id = a.program_id;
    v_points := ceil(p_amount / (p.burn_rules ->> 'point_value')::numeric);
    IF v_points < COALESCE((p.burn_rules ->> 'min_points')::numeric, 0) THEN
      RAISE EXCEPTION 'minimum redemption is % points', p.burn_rules ->> 'min_points';
    END IF;
    PERFORM crm.loyalty_post(a.id, 'redeem', -v_points, 'sale', p_sale_id, s.doc_no);
    RETURN a.id;

  ELSIF p_kind IN ('refund_store_credit','refund_gift_card') THEN       -- from post_return (p_sale_id = return id)
    IF v_acc IS NULL THEN
      SELECT currency_code INTO v_ccy FROM sales.sale_returns WHERE tenant_id = app.current_tenant_id() AND id = p_sale_id;
      v_acc := (sales.issue_stored_value('store_credit', v_ccy, 0, NULL, NULL, NULL, 'sale_return', p_sale_id)).id;
    END IF;
    PERFORM sales.sv_post(v_acc, 'refund', -p_amount, 'sale_return', p_sale_id, 'refund');
    RETURN v_acc;
  END IF;
  RAISE EXCEPTION 'tender kind % is not supported', p_kind;
END $$;

CREATE FUNCTION sales.sv_on_sale_event(p_event text, p_sale_id uuid, p_business_date date, p_doc_id uuid)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE e record;
BEGIN
  IF p_event = 'sale.voided' THEN
    FOR e IN SELECT * FROM sales.stored_value_ledger
              WHERE tenant_id = app.current_tenant_id() AND source_doc_type = 'sale' AND source_doc_id = p_sale_id
    LOOP
      PERFORM sales.sv_post(e.account_id, 'void', -e.amount, 'sale_void', p_sale_id, 'void');
    END LOOP;
  END IF;
END $$;

-- 00014 hook: everything that reacts to sales.
CREATE OR REPLACE FUNCTION sales.hook_after_sale(p_event text, p_sale_id uuid, p_business_date date, p_doc_id uuid)
RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  PERFORM crm.loyalty_on_sale_event(p_event, p_sale_id, p_business_date, p_doc_id);
  PERFORM sales.sv_on_sale_event(p_event, p_sale_id, p_business_date, p_doc_id);
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION sales.hook_after_sale(p_event text, p_sale_id uuid, p_business_date date, p_doc_id uuid)
RETURNS void LANGUAGE plpgsql AS $$ BEGIN NULL; END $$;
CREATE OR REPLACE FUNCTION sales.hook_capture_stored_value(p_sale_id uuid, p_business_date date, p_payment_id uuid,
                                                           p_kind text, p_amount numeric, p_payment jsonb)
RETURNS uuid LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'tender kind % is not available yet', p_kind;
END $$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS sales.sv_on_sale_event(text, uuid, date, uuid);
DROP FUNCTION IF EXISTS sales.issue_stored_value(text, char, numeric, uuid, text, timestamptz, text, uuid);
DROP FUNCTION IF EXISTS sales.sv_post(uuid, text, numeric, text, uuid, text);
DROP FUNCTION IF EXISTS crm.loyalty_on_sale_event(text, uuid, date, uuid);
DROP FUNCTION IF EXISTS crm.loyalty_expire(uuid);
DROP FUNCTION IF EXISTS crm.loyalty_account_for(uuid, boolean);
DROP FUNCTION IF EXISTS crm.loyalty_post(uuid, text, numeric, text, uuid, text);
DELETE FROM iam.permissions WHERE code IN ('loyalty.manage','stored_value.manage');
DROP TABLE IF EXISTS sales.stored_value_ledger, sales.stored_value_accounts, crm.loyalty_ledger,
  crm.loyalty_accounts, crm.loyalty_programs CASCADE;
