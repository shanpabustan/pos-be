-- +goose Up
-- =============================================================================
-- Phase 9: subscription control (platform console).
--
--   * Plans get a price, billing period, trial and grace days; they can be
--     edited and retired (is_active).
--   * A tenant's live subscription snapshots the price and carries add-on
--     modules and per-tenant limit overrides (custom deals).
--   * Plan limits are enforced in the database:
--       max_locations  -> org.locations (status <> 'closed')       hard
--       max_terminals  -> org.terminals (status <> 'retired')      hard
--       modules        -> platform.tenant_features (plan + add-ons) hard
--       max_staff      -> reported as over-limit only               soft
--     A tenant with no live subscription is not limited (internal/legacy).
--   * Lifecycle (platform.run_subscription_lifecycle, hourly in cmd/worker):
--       trial / period end without payment -> past_due
--       past_due beyond grace_days         -> expired, tenant suspended (billing)
--       cancel at period end               -> cancelled, tenant suspended (cancelled)
--   * Manual billing: platform.record_subscription_payment extends the paid
--     period and lifts a billing suspension.
--   * platform.subscription_events is the subscription history.
-- =============================================================================

-- ------------------------------------------------------------------ plans --
ALTER TABLE platform.plans
  ADD COLUMN price          numeric(12,2) NOT NULL DEFAULT 0 CHECK (price >= 0),
  ADD COLUMN currency_code  char(3)       NOT NULL DEFAULT 'PHP' REFERENCES ref.currencies (code),
  ADD COLUMN billing_period text          NOT NULL DEFAULT 'monthly' CHECK (billing_period IN ('monthly','yearly')),
  ADD COLUMN trial_days     integer       NOT NULL DEFAULT 30 CHECK (trial_days BETWEEN 0 AND 365),
  ADD COLUMN grace_days     integer       NOT NULL DEFAULT 7 CHECK (grace_days BETWEEN 0 AND 90),
  ADD COLUMN description    text,
  ADD COLUMN updated_at     timestamptz   NOT NULL DEFAULT now(),
  ADD COLUMN updated_by     uuid,
  ADD COLUMN version        integer       NOT NULL DEFAULT 1;
CREATE TRIGGER trg_touch_row BEFORE UPDATE ON platform.plans
  FOR EACH ROW EXECUTE FUNCTION app.tg_touch_row();

-- ---------------------------------------------------------- subscriptions --
ALTER TABLE platform.tenant_subscriptions
  ADD COLUMN price                numeric(12,2),
  ADD COLUMN currency_code        char(3) REFERENCES ref.currencies (code),
  ADD COLUMN billing_period       text CHECK (billing_period IN ('monthly','yearly')),
  ADD COLUMN addon_modules        text[]      NOT NULL DEFAULT '{}',
  ADD COLUMN limit_overrides      jsonb       NOT NULL DEFAULT '{}',
  ADD COLUMN cancel_at_period_end boolean     NOT NULL DEFAULT false,
  ADD COLUMN cancelled_at         timestamptz,
  ADD COLUMN cancel_reason        text,
  ADD COLUMN notes                text;

-- Snapshot existing subscriptions from their plan.
UPDATE platform.tenant_subscriptions s
   SET price = p.price, currency_code = p.currency_code, billing_period = p.billing_period
  FROM platform.plans p WHERE p.id = s.plan_id AND s.price IS NULL;

-- Why a tenant is suspended: lifecycle lifts only billing/cancelled suspensions.
ALTER TABLE platform.tenants
  ADD COLUMN suspended_reason text CHECK (suspended_reason IN ('manual','billing','cancelled'));

CREATE TABLE platform.subscription_events (
  tenant_id        uuid         NOT NULL REFERENCES platform.tenants (id),
  id               uuid         NOT NULL DEFAULT uuidv7(),
  subscription_id  uuid,
  event            text         NOT NULL,  -- created, plan_changed, extended, payment, past_due, expired,
                                           -- cancel_scheduled, cancelled, reactivated, limits_changed
  from_status      text,
  to_status        text,
  details          jsonb        NOT NULL DEFAULT '{}',
  actor_user_id    uuid,                   -- NULL = lifecycle job
  created_at       timestamptz  NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, subscription_id) REFERENCES platform.tenant_subscriptions (tenant_id, id)
);
CREATE INDEX ix_subscription_events_tenant ON platform.subscription_events (tenant_id, created_at DESC);
SELECT app.register_table('platform.subscription_events');

CREATE TABLE platform.subscription_payments (
  tenant_id        uuid           NOT NULL REFERENCES platform.tenants (id),
  id               uuid           NOT NULL DEFAULT uuidv7(),
  subscription_id  uuid           NOT NULL,
  amount           numeric(12,2)  NOT NULL CHECK (amount > 0),
  currency_code    char(3)        NOT NULL REFERENCES ref.currencies (code),
  periods          integer        NOT NULL DEFAULT 1 CHECK (periods BETWEEN 1 AND 36),
  period_start     timestamptz    NOT NULL,
  period_end       timestamptz    NOT NULL,
  method           text           NOT NULL DEFAULT 'bank_transfer'
                   CHECK (method IN ('bank_transfer','card','ewallet','cash','check','other')),
  reference        text,
  paid_at          timestamptz    NOT NULL DEFAULT now(),
  recorded_by      uuid,
  notes            text,
  created_at       timestamptz    NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, subscription_id) REFERENCES platform.tenant_subscriptions (tenant_id, id),
  CHECK (period_end > period_start)
);
CREATE INDEX ix_subscription_payments_tenant ON platform.subscription_payments (tenant_id, paid_at DESC);
SELECT app.register_table('platform.subscription_payments');
REVOKE UPDATE, DELETE ON platform.subscription_payments FROM app_user, app_platform;  -- append-only

-- +goose StatementBegin
-- --------------------------------------------------------------- helpers --
CREATE FUNCTION platform.period_interval(p_period text, p_count integer DEFAULT 1)
RETURNS interval LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE p_period WHEN 'yearly' THEN make_interval(years => p_count) ELSE make_interval(months => p_count) END
$$;

-- Plain (invoker) functions: tenant isolation (RLS) still applies to the
-- caller, so a tenant can only ever read its own subscription and counts.
CREATE FUNCTION platform.live_subscription(p_tenant uuid)
RETURNS platform.tenant_subscriptions LANGUAGE sql STABLE AS $$
  SELECT * FROM platform.tenant_subscriptions
   WHERE tenant_id = p_tenant AND status IN ('trialing','active','past_due')
   ORDER BY created_at DESC LIMIT 1
$$;

-- Effective limits: plan limits overridden per tenant. NULL = not limited.
CREATE FUNCTION platform.effective_limits(p_tenant uuid)
RETURNS jsonb LANGUAGE sql STABLE AS $$
  SELECT p.limits || s.limit_overrides
    FROM platform.tenant_subscriptions s JOIN platform.plans p ON p.id = s.plan_id
   WHERE s.tenant_id = p_tenant AND s.status IN ('trialing','active','past_due')
   ORDER BY s.created_at DESC LIMIT 1
$$;

-- Modules the subscription allows (plan + add-ons). NULL = not limited.
CREATE FUNCTION platform.allowed_modules(p_tenant uuid)
RETURNS text[] LANGUAGE sql STABLE AS $$
  SELECT ARRAY(SELECT DISTINCT m FROM unnest(p.included_modules || s.addon_modules) m)
    FROM platform.tenant_subscriptions s JOIN platform.plans p ON p.id = s.plan_id
   WHERE s.tenant_id = p_tenant AND s.status IN ('trialing','active','past_due')
   ORDER BY s.created_at DESC LIMIT 1
$$;

-- Counts every row of the tenant, not only what a location-scoped user sees:
-- the location scope is widened for this one statement and restored right
-- after (an error aborts the transaction, so it cannot leak).
CREATE FUNCTION platform.usage_count(p_tenant uuid, p_what text)
RETURNS bigint LANGUAGE plpgsql AS $$
DECLARE
  v_scope text := COALESCE(current_setting('app.location_ids', true), '');
  v_n     bigint;
BEGIN
  PERFORM set_config('app.location_ids', '*', true);
  SELECT CASE p_what
    WHEN 'locations' THEN (SELECT count(*) FROM org.locations WHERE tenant_id = p_tenant AND status <> 'closed')
    WHEN 'terminals' THEN (SELECT count(*) FROM org.terminals WHERE tenant_id = p_tenant AND status <> 'retired')
    WHEN 'staff'     THEN (SELECT count(*) FROM iam.tenant_memberships
                            WHERE tenant_id = p_tenant AND status = 'active' AND NOT is_platform_support)
  END INTO v_n;
  PERFORM set_config('app.location_ids', v_scope, true);
  RETURN v_n;
END $$;

-- BEFORE INSERT/UPDATE on org.locations and org.terminals.
-- TG_ARGV: limit key, usage key, label, "inactive" status value.
CREATE FUNCTION platform.tg_enforce_plan_limit() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  v_limit bigint;
  v_used  bigint;
BEGIN
  IF NEW.status = TG_ARGV[3] THEN RETURN NEW; END IF;                       -- not counted
  IF TG_OP = 'UPDATE' AND OLD.status <> TG_ARGV[3] THEN RETURN NEW; END IF;  -- already counted
  v_limit := (platform.effective_limits(NEW.tenant_id) ->> TG_ARGV[0])::bigint;
  IF v_limit IS NULL THEN RETURN NEW; END IF;
  v_used := platform.usage_count(NEW.tenant_id, TG_ARGV[1]);
  IF v_used >= v_limit THEN
    RAISE EXCEPTION 'plan limit reached: the subscription allows % %', v_limit, TG_ARGV[2]
      USING HINT = 'upgrade the plan or ask the platform admin to raise ' || TG_ARGV[0];
  END IF;
  RETURN NEW;
END $$;

-- BEFORE INSERT/UPDATE on platform.tenant_features.
CREATE FUNCTION platform.tg_enforce_plan_modules() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  v_allowed text[];
BEGIN
  IF NOT NEW.is_enabled THEN RETURN NEW; END IF;
  IF EXISTS (SELECT 1 FROM platform.modules WHERE code = NEW.module_code AND is_core) THEN RETURN NEW; END IF;
  v_allowed := platform.allowed_modules(NEW.tenant_id);
  IF v_allowed IS NOT NULL AND NOT NEW.module_code = ANY (v_allowed) THEN
    RAISE EXCEPTION 'module % is not included in the subscription; add it as an add-on or change the plan', NEW.module_code;
  END IF;
  RETURN NEW;
END $$;
-- +goose StatementEnd

CREATE TRIGGER trg_plan_limit BEFORE INSERT OR UPDATE OF status ON org.locations
  FOR EACH ROW EXECUTE FUNCTION platform.tg_enforce_plan_limit('max_locations', 'locations', 'stores / warehouses', 'closed');
CREATE TRIGGER trg_plan_limit BEFORE INSERT OR UPDATE OF status ON org.terminals
  FOR EACH ROW EXECUTE FUNCTION platform.tg_enforce_plan_limit('max_terminals', 'terminals', 'terminals', 'retired');
CREATE TRIGGER trg_plan_modules BEFORE INSERT OR UPDATE OF is_enabled ON platform.tenant_features
  FOR EACH ROW EXECUTE FUNCTION platform.tg_enforce_plan_modules();

-- +goose StatementBegin
-- ------------------------------------------------------------ lifecycle --
CREATE FUNCTION platform.log_subscription_event(p_tenant uuid, p_sub uuid, p_event text, p_from text, p_to text,
                                                p_details jsonb, p_actor uuid)
RETURNS void LANGUAGE sql AS $$
  INSERT INTO platform.subscription_events (tenant_id, subscription_id, event, from_status, to_status, details, actor_user_id)
  VALUES (p_tenant, p_sub, p_event, p_from, p_to, COALESCE(p_details, '{}'), p_actor)
$$;

-- Suspend for billing / lift a billing suspension (manual suspensions stay).
CREATE FUNCTION platform.set_billing_suspension(p_tenant uuid, p_suspend boolean, p_reason text DEFAULT 'billing')
RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  IF p_suspend THEN
    UPDATE platform.tenants SET status = 'suspended', suspended_reason = p_reason
     WHERE id = p_tenant AND status IN ('trial','active');
  ELSE
    UPDATE platform.tenants SET status = 'active', suspended_reason = NULL
     WHERE id = p_tenant AND status = 'suspended' AND suspended_reason IN ('billing','cancelled');
  END IF;
END $$;

-- Move a tenant to a plan. The previous live subscription is closed; add-ons
-- and limit overrides carry over; a paid period that has not ended is kept.
CREATE FUNCTION platform.change_plan(p_tenant uuid, p_plan_code text, p_status text, p_period_end timestamptz, p_actor uuid)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_plan   platform.plans;
  v_cur    platform.tenant_subscriptions;
  v_tenant platform.tenants;
  v_status text;
  v_end    timestamptz;
  v_id     uuid;
BEGIN
  SELECT * INTO v_tenant FROM platform.tenants WHERE id = p_tenant;
  IF NOT FOUND THEN RAISE EXCEPTION 'tenant not found'; END IF;
  SELECT * INTO v_plan FROM platform.plans WHERE code = p_plan_code::citext AND is_active;
  IF NOT FOUND THEN RAISE EXCEPTION 'unknown or retired plan %', p_plan_code; END IF;
  v_cur := platform.live_subscription(p_tenant);

  v_status := COALESCE(p_status, CASE WHEN v_tenant.status = 'trial' THEN 'trialing' ELSE 'active' END);
  v_end := COALESCE(p_period_end,
                    CASE WHEN v_cur.id IS NOT NULL AND v_cur.current_period_end > now() THEN v_cur.current_period_end END,
                    now() + CASE WHEN v_status = 'trialing' THEN make_interval(days => greatest(v_plan.trial_days, 1))
                                 ELSE platform.period_interval(v_plan.billing_period) END);

  IF v_cur.id IS NOT NULL THEN
    UPDATE platform.tenant_subscriptions SET status = 'cancelled', cancelled_at = now(), cancel_reason = 'plan changed'
     WHERE tenant_id = p_tenant AND id = v_cur.id;
  END IF;
  INSERT INTO platform.tenant_subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end,
                                             price, currency_code, billing_period, addon_modules, limit_overrides)
  VALUES (p_tenant, v_plan.id, v_status, now(), v_end, v_plan.price, v_plan.currency_code, v_plan.billing_period,
          COALESCE(v_cur.addon_modules, '{}'), COALESCE(v_cur.limit_overrides, '{}'))
  RETURNING id INTO v_id;
  PERFORM platform.log_subscription_event(p_tenant, v_id, CASE WHEN v_cur.id IS NULL THEN 'created' ELSE 'plan_changed' END,
            v_cur.status, v_status,
            jsonb_build_object('plan', v_plan.code::text, 'from_subscription', v_cur.id, 'period_end', v_end), p_actor);
  IF v_status IN ('trialing','active') THEN PERFORM platform.set_billing_suspension(p_tenant, false); END IF;
  RETURN v_id;
END $$;

-- Extend the trial or the current period (no payment), e.g. a goodwill week.
CREATE FUNCTION platform.extend_subscription(p_tenant uuid, p_until timestamptz, p_reason text, p_actor uuid)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_cur platform.tenant_subscriptions;
  v_to  text;
BEGIN
  v_cur := platform.live_subscription(p_tenant);
  IF v_cur.id IS NULL THEN RAISE EXCEPTION 'tenant has no live subscription'; END IF;
  IF p_until <= greatest(v_cur.current_period_end, now()) THEN
    RAISE EXCEPTION 'the new end must be after the current end (%)', v_cur.current_period_end;
  END IF;
  v_to := CASE WHEN v_cur.status = 'past_due' THEN 'active' ELSE v_cur.status END;
  UPDATE platform.tenant_subscriptions SET current_period_end = p_until, status = v_to
   WHERE tenant_id = p_tenant AND id = v_cur.id;
  PERFORM platform.log_subscription_event(p_tenant, v_cur.id, 'extended', v_cur.status, v_to,
            jsonb_build_object('from', v_cur.current_period_end, 'to', p_until, 'reason', p_reason), p_actor);
  PERFORM platform.set_billing_suspension(p_tenant, false);
  RETURN v_cur.id;
END $$;

CREATE FUNCTION platform.cancel_subscription(p_tenant uuid, p_at_period_end boolean, p_reason text, p_actor uuid)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_cur platform.tenant_subscriptions;
BEGIN
  v_cur := platform.live_subscription(p_tenant);
  IF v_cur.id IS NULL THEN RAISE EXCEPTION 'tenant has no live subscription'; END IF;
  IF p_at_period_end THEN
    UPDATE platform.tenant_subscriptions SET cancel_at_period_end = true, cancel_reason = p_reason
     WHERE tenant_id = p_tenant AND id = v_cur.id;
    PERFORM platform.log_subscription_event(p_tenant, v_cur.id, 'cancel_scheduled', v_cur.status, v_cur.status,
              jsonb_build_object('at', v_cur.current_period_end, 'reason', p_reason), p_actor);
  ELSE
    UPDATE platform.tenant_subscriptions SET status = 'cancelled', cancelled_at = now(), cancel_reason = p_reason
     WHERE tenant_id = p_tenant AND id = v_cur.id;
    PERFORM platform.log_subscription_event(p_tenant, v_cur.id, 'cancelled', v_cur.status, 'cancelled',
              jsonb_build_object('reason', p_reason), p_actor);
    PERFORM platform.set_billing_suspension(p_tenant, true, 'cancelled');
  END IF;
  RETURN v_cur.id;
END $$;

-- Undo a scheduled cancellation, or revive the latest cancelled/expired subscription.
CREATE FUNCTION platform.reactivate_subscription(p_tenant uuid, p_period_end timestamptz, p_actor uuid)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_cur platform.tenant_subscriptions;
  v_end timestamptz;
BEGIN
  v_cur := platform.live_subscription(p_tenant);
  IF v_cur.id IS NOT NULL THEN
    IF NOT v_cur.cancel_at_period_end THEN RAISE EXCEPTION 'the subscription is already live'; END IF;
    UPDATE platform.tenant_subscriptions SET cancel_at_period_end = false, cancel_reason = NULL
     WHERE tenant_id = p_tenant AND id = v_cur.id;
    PERFORM platform.log_subscription_event(p_tenant, v_cur.id, 'reactivated', v_cur.status, v_cur.status,
              '{"undo":"cancel_at_period_end"}', p_actor);
    RETURN v_cur.id;
  END IF;
  SELECT * INTO v_cur FROM platform.tenant_subscriptions
   WHERE tenant_id = p_tenant AND status IN ('cancelled','expired') ORDER BY created_at DESC LIMIT 1;
  IF NOT FOUND THEN RAISE EXCEPTION 'tenant has no subscription to reactivate'; END IF;
  v_end := COALESCE(p_period_end, now() + platform.period_interval(COALESCE(v_cur.billing_period, 'monthly')));
  UPDATE platform.tenant_subscriptions
     SET status = 'active', cancelled_at = NULL, cancel_at_period_end = false, cancel_reason = NULL,
         current_period_end = v_end
   WHERE tenant_id = p_tenant AND id = v_cur.id;
  PERFORM platform.log_subscription_event(p_tenant, v_cur.id, 'reactivated', v_cur.status, 'active',
            jsonb_build_object('period_end', v_end), p_actor);
  PERFORM platform.set_billing_suspension(p_tenant, false);
  RETURN v_cur.id;
END $$;

-- Manual billing: record a payment for p_periods billing periods. The paid
-- period starts at the current end (or now, when it has lapsed).
CREATE FUNCTION platform.record_subscription_payment(p_tenant uuid, p_amount numeric, p_currency text, p_periods integer,
                                                     p_method text, p_reference text, p_paid_at timestamptz,
                                                     p_notes text, p_actor uuid)
RETURNS uuid LANGUAGE plpgsql AS $$
DECLARE
  v_cur   platform.tenant_subscriptions;
  v_start timestamptz;
  v_end   timestamptz;
  v_id    uuid;
BEGIN
  v_cur := platform.live_subscription(p_tenant);
  IF v_cur.id IS NULL THEN
    SELECT * INTO v_cur FROM platform.tenant_subscriptions
     WHERE tenant_id = p_tenant AND status = 'expired' ORDER BY created_at DESC LIMIT 1;
  END IF;
  IF v_cur.id IS NULL THEN RAISE EXCEPTION 'tenant has no subscription to pay for; set a plan first'; END IF;

  v_start := CASE WHEN v_cur.status = 'trialing' OR v_cur.current_period_end < now() THEN now()
                  ELSE v_cur.current_period_end END;
  v_end := v_start + platform.period_interval(COALESCE(v_cur.billing_period, 'monthly'), COALESCE(p_periods, 1));

  INSERT INTO platform.subscription_payments (tenant_id, subscription_id, amount, currency_code, periods,
                                              period_start, period_end, method, reference, paid_at, recorded_by, notes)
  VALUES (p_tenant, v_cur.id, p_amount, COALESCE(upper(p_currency), v_cur.currency_code, 'PHP'), COALESCE(p_periods, 1),
          v_start, v_end, COALESCE(p_method, 'bank_transfer'), p_reference, COALESCE(p_paid_at, now()), p_actor, p_notes)
  RETURNING id INTO v_id;
  UPDATE platform.tenant_subscriptions
     SET status = 'active', current_period_end = v_end, cancelled_at = NULL
   WHERE tenant_id = p_tenant AND id = v_cur.id;
  PERFORM platform.log_subscription_event(p_tenant, v_cur.id, 'payment', v_cur.status, 'active',
            jsonb_build_object('payment_id', v_id, 'amount', p_amount, 'period_end', v_end, 'reference', p_reference), p_actor);
  UPDATE platform.tenants SET status = 'active', suspended_reason = NULL
   WHERE id = p_tenant AND (status = 'trial' OR (status = 'suspended' AND suspended_reason IN ('billing','cancelled')));
  RETURN v_id;
END $$;

-- Hourly (cmd/worker). Returns what changed.
CREATE FUNCTION platform.run_subscription_lifecycle()
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  r record;
  v_past integer := 0; v_exp integer := 0; v_can integer := 0;
BEGIN
  FOR r IN SELECT s.* FROM platform.tenant_subscriptions s
            WHERE s.status IN ('trialing','active','past_due') AND s.cancel_at_period_end AND s.current_period_end < now()
  LOOP
    UPDATE platform.tenant_subscriptions SET status = 'cancelled', cancelled_at = now() WHERE tenant_id = r.tenant_id AND id = r.id;
    PERFORM platform.log_subscription_event(r.tenant_id, r.id, 'cancelled', r.status, 'cancelled', '{"by":"lifecycle"}', NULL);
    PERFORM platform.set_billing_suspension(r.tenant_id, true, 'cancelled');
    v_can := v_can + 1;
  END LOOP;

  FOR r IN SELECT s.* FROM platform.tenant_subscriptions s
            WHERE s.status IN ('trialing','active') AND s.current_period_end < now()
  LOOP
    UPDATE platform.tenant_subscriptions SET status = 'past_due' WHERE tenant_id = r.tenant_id AND id = r.id;
    PERFORM platform.log_subscription_event(r.tenant_id, r.id, 'past_due', r.status, 'past_due',
              jsonb_build_object('period_end', r.current_period_end), NULL);
    v_past := v_past + 1;
  END LOOP;

  FOR r IN SELECT s.*, p.grace_days FROM platform.tenant_subscriptions s JOIN platform.plans p ON p.id = s.plan_id
            WHERE s.status = 'past_due' AND s.current_period_end + make_interval(days => p.grace_days) < now()
  LOOP
    UPDATE platform.tenant_subscriptions SET status = 'expired' WHERE tenant_id = r.tenant_id AND id = r.id;
    PERFORM platform.log_subscription_event(r.tenant_id, r.id, 'expired', 'past_due', 'expired',
              jsonb_build_object('grace_days', r.grace_days), NULL);
    PERFORM platform.set_billing_suspension(r.tenant_id, true, 'billing');
    v_exp := v_exp + 1;
  END LOOP;
  RETURN jsonb_build_object('past_due', v_past, 'expired', v_exp, 'cancelled', v_can);
END $$;
-- +goose StatementEnd

GRANT EXECUTE ON FUNCTION platform.change_plan(uuid, text, text, timestamptz, uuid),
                          platform.extend_subscription(uuid, timestamptz, text, uuid),
                          platform.cancel_subscription(uuid, boolean, text, uuid),
                          platform.reactivate_subscription(uuid, timestamptz, uuid),
                          platform.record_subscription_payment(uuid, numeric, text, integer, text, text, timestamptz, text, uuid),
                          platform.run_subscription_lifecycle(),
                          platform.set_billing_suspension(uuid, boolean, text),
                          platform.log_subscription_event(uuid, uuid, text, text, text, jsonb, uuid)
  TO app_platform;
REVOKE EXECUTE ON FUNCTION platform.change_plan(uuid, text, text, timestamptz, uuid),
                           platform.extend_subscription(uuid, timestamptz, text, uuid),
                           platform.cancel_subscription(uuid, boolean, text, uuid),
                           platform.reactivate_subscription(uuid, timestamptz, uuid),
                           platform.record_subscription_payment(uuid, numeric, text, integer, text, text, timestamptz, text, uuid),
                           platform.run_subscription_lifecycle(),
                           platform.set_billing_suspension(uuid, boolean, text),
                           platform.log_subscription_event(uuid, uuid, text, text, text, jsonb, uuid)
  FROM PUBLIC;

-- +goose StatementBegin
-- Provisioning (00022) with the subscription snapshot + add-ons.
CREATE OR REPLACE FUNCTION platform.provision_tenant(p jsonb)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  v_country   ref.countries;
  v_tenant    uuid := uuidv7();
  v_slug      text := lower(trim(p ->> 'slug'));
  v_code      text;
  v_currency  text;
  v_tz        text;
  v_plan      platform.plans;
  v_modules   text[];
  v_bad       text;
  v_owner     jsonb := p -> 'owner';
  v_user      uuid;
  v_user_new  boolean := false;
  v_root      uuid := uuidv7();
  v_le_unit   uuid := uuidv7();
  v_le        uuid := uuidv7();
  v_juris     uuid := uuidv7();
  v_tax_std   uuid := uuidv7();
  v_tax_ex    uuid := uuidv7();
  v_fiscal    uuid;
  v_vat       numeric;
  v_role_own  uuid;
  v_member    uuid := uuidv7();
  v_pl        uuid := uuidv7();
  v_loc_unit  uuid;
  v_loc       uuid;
  v_term      uuid;
  v_sub       uuid;
BEGIN
  IF v_slug IS NULL OR v_slug !~ '^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$' THEN
    RAISE EXCEPTION 'slug must be 3-50 characters: lowercase letters, digits and hyphens';
  END IF;
  IF EXISTS (SELECT 1 FROM platform.tenants WHERE slug = v_slug::citext) THEN
    RAISE EXCEPTION 'slug "%" is already taken', v_slug;
  END IF;
  IF COALESCE(trim(p ->> 'name'), '') = '' THEN RAISE EXCEPTION 'name is required'; END IF;
  SELECT * INTO v_country FROM ref.countries WHERE code = upper(p ->> 'country_code');
  IF NOT FOUND THEN RAISE EXCEPTION 'unsupported country %', p ->> 'country_code'; END IF;
  IF v_owner IS NULL OR COALESCE(v_owner ->> 'email', '') = '' THEN RAISE EXCEPTION 'owner.email is required'; END IF;

  v_currency := COALESCE(upper(p ->> 'base_currency'), v_country.default_currency);
  v_tz       := COALESCE(p ->> 'timezone', v_country.default_timezone);
  v_code     := left(upper(replace(v_slug, '-', '_')), 30);

  -- plan + modules -------------------------------------------------------
  IF p ? 'plan_code' THEN
    SELECT * INTO v_plan FROM platform.plans WHERE code = (p ->> 'plan_code')::citext AND is_active;
    IF NOT FOUND THEN RAISE EXCEPTION 'unknown plan %', p ->> 'plan_code'; END IF;
  END IF;
  SELECT array_agg(DISTINCT m) INTO v_modules
    FROM unnest(COALESCE(v_plan.included_modules, '{}') ||
                COALESCE(ARRAY(SELECT jsonb_array_elements_text(p -> 'modules')), '{}')) m
   WHERE m <> 'retail_core';
  SELECT string_agg(m, ', ') INTO v_bad FROM unnest(v_modules) m
   WHERE NOT EXISTS (SELECT 1 FROM platform.modules WHERE code = m);
  IF v_bad IS NOT NULL THEN RAISE EXCEPTION 'unknown module(s): %', v_bad; END IF;

  -- tenant (platform level) ------------------------------------------------
  INSERT INTO platform.tenants (id, slug, name, status, country_code, base_currency, default_timezone, default_locale)
  VALUES (v_tenant, v_slug, trim(p ->> 'name'), COALESCE(p ->> 'status', 'trial'), v_country.code,
          v_currency, v_tz, COALESCE(p ->> 'locale', v_country.default_locale));

  -- From here on every default / trigger sees the new tenant.
  PERFORM set_config('app.tenant_id', v_tenant::text, true);
  PERFORM set_config('app.location_ids', '*', true);

  IF v_plan.id IS NOT NULL THEN
    -- price snapshot; requested modules outside the plan become add-ons
    INSERT INTO platform.tenant_subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end,
                                               price, currency_code, billing_period, addon_modules)
    VALUES (v_tenant, v_plan.id, CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial' THEN 'trialing' ELSE 'active' END,
            now(), now() + CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial'
                                THEN make_interval(days => greatest(v_plan.trial_days, 1))
                                ELSE platform.period_interval(v_plan.billing_period) END,
            v_plan.price, v_plan.currency_code, v_plan.billing_period,
            ARRAY(SELECT m FROM unnest(COALESCE(v_modules, '{}')) m WHERE NOT m = ANY (v_plan.included_modules)))
    RETURNING id INTO v_sub;
    PERFORM platform.log_subscription_event(v_tenant, v_sub, 'created', NULL,
              CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial' THEN 'trialing' ELSE 'active' END,
              jsonb_build_object('plan', v_plan.code::text, 'by', 'provisioning'), app.current_user_id());
  END IF;
  INSERT INTO platform.tenant_features (tenant_id, module_code)
  SELECT v_tenant, m FROM unnest(v_modules) m;

  -- owner user (global) ------------------------------------------------------
  SELECT id INTO v_user FROM iam.users WHERE email = (v_owner ->> 'email')::citext;
  IF v_user IS NULL THEN
    INSERT INTO iam.users (email, display_name, password_hash, status)
    VALUES ((v_owner ->> 'email')::citext, COALESCE(v_owner ->> 'display_name', v_owner ->> 'email'),
            v_owner ->> 'password_hash', 'active')
    RETURNING id INTO v_user;
    v_user_new := true;
  END IF;

  -- org skeleton -----------------------------------------------------------
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name)
  VALUES (v_tenant, v_root, NULL, 'root', v_code, trim(p ->> 'name'));
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name, ownership_type)
  VALUES (v_tenant, v_le_unit, v_root, 'legal_entity', 'LE_MAIN',
          COALESCE(p #>> '{legal_entity,registered_name}', trim(p ->> 'name')), 'corporate');

  -- tax: one jurisdiction, standard + exempt categories ----------------------
  v_vat := COALESCE((p ->> 'vat_rate')::numeric,
                    CASE v_country.code WHEN 'PH' THEN 12 WHEN 'SG' THEN 9 WHEN 'ID' THEN 11 WHEN 'TH' THEN 7
                                        WHEN 'VN' THEN 10 WHEN 'AU' THEN 10 ELSE 0 END);
  INSERT INTO tax.jurisdictions (tenant_id, id, country_code, code, name)
  VALUES (v_tenant, v_juris, v_country.code, v_country.code, v_country.name);
  INSERT INTO tax.tax_categories (tenant_id, id, code, name) VALUES
    (v_tenant, v_tax_std, 'VATABLE', 'Standard rated'),
    (v_tenant, v_tax_ex,  'VAT_EXEMPT', 'Exempt');
  INSERT INTO tax.tax_rates (tenant_id, jurisdiction_id, tax_category_id, tax_code, name, rate, report_bucket, valid_from) VALUES
    (v_tenant, v_juris, v_tax_std, 'VAT', 'VAT ' || trim(to_char(v_vat, 'FM990.##')) || '%', v_vat, 'vatable', '2000-01-01'),
    (v_tenant, v_juris, v_tax_ex,  'VAT', 'VAT exempt', 0, 'vat_exempt', '2000-01-01');
  IF v_country.code = 'PH' THEN
    v_fiscal := uuidv7();
    INSERT INTO tax.fiscal_profiles (tenant_id, id, country_code, code, name, rules)
    VALUES (v_tenant, v_fiscal, 'PH', 'PH_BIR', 'Philippines BIR',
      '{"receipt_doc_type":"sales_invoice","receipt_reset":"never","requires_terminal_permit":true,
        "accumulated_grand_total":true,"x_reading":true,"z_reading":true,"void_requires_reason":true,
        "show_vat_breakdown":["vatable","vat_exempt","zero_rated","vat_amount"]}');
  END IF;

  INSERT INTO org.legal_entities (tenant_id, id, org_unit_id, registered_name, tax_id, is_vat_registered,
                                  country_code, functional_currency, fiscal_profile_id)
  VALUES (v_tenant, v_le, v_le_unit, COALESCE(p #>> '{legal_entity,registered_name}', trim(p ->> 'name')),
          p #>> '{legal_entity,tax_id}', COALESCE((p #>> '{legal_entity,is_vat_registered}')::boolean, v_vat > 0),
          v_country.code, v_currency, v_fiscal);

  -- roles ---------------------------------------------------------------------
  INSERT INTO iam.roles (tenant_id, code, name, is_system)
  VALUES (v_tenant, 'owner', 'Owner', true) RETURNING id INTO v_role_own;
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT v_tenant, v_role_own, code FROM iam.permissions;

  WITH r(code, name, perms) AS (VALUES
    ('manager', 'Store manager', ARRAY['sales.sell','sales.view','sales.void','sales.refund','sales.discount_manual',
       'sales.price_override','cash.open_close','cash.pay_in_out','fiscal.reading','catalog.view','crm.view','crm.manage',
       'inventory.view','inventory.adjust','inventory.transfer','inventory.count','purchasing.manage','purchasing.receive',
       'loyalty.manage','stored_value.manage','reports.view','fnb.serve','fnb.kitchen','fnb.manage']),
    ('cashier', 'Cashier', ARRAY['sales.sell','cash.open_close','catalog.view','crm.view']),
    ('server',  'Server',  ARRAY['fnb.serve','sales.sell','cash.open_close','catalog.view','crm.view']),
    ('kitchen', 'Kitchen', ARRAY['fnb.kitchen']),
    ('stock_clerk', 'Stock clerk', ARRAY['inventory.view','inventory.adjust','inventory.transfer','inventory.count',
       'purchasing.receive','catalog.view'])),
  ins AS (
    INSERT INTO iam.roles (tenant_id, code, name, is_system)
    SELECT v_tenant, r.code, r.name, true FROM r RETURNING id, code)
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT v_tenant, ins.id, perm
    FROM ins JOIN r ON r.code = ins.code::text, unnest(r.perms) perm
   WHERE EXISTS (SELECT 1 FROM iam.permissions WHERE code = perm);

  INSERT INTO iam.tenant_memberships (tenant_id, id, user_id, employee_code)
  VALUES (v_tenant, v_member, v_user, 'OWNER');
  INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id)
  VALUES (v_tenant, v_member, v_role_own, v_root);

  -- catalog / pricing / sales defaults ------------------------------------------
  INSERT INTO catalog.uoms (tenant_id, code, name, uom_class, decimals, class_factor) VALUES
    (v_tenant, 'PCS', 'Piece', 'count', 0, 1),
    (v_tenant, 'KG', 'Kilogram', 'weight', 3, 1000),
    (v_tenant, 'G', 'Gram', 'weight', 0, 1),
    (v_tenant, 'L', 'Litre', 'volume', 3, 1000),
    (v_tenant, 'ML', 'Millilitre', 'volume', 0, 1),
    (v_tenant, 'BOX', 'Box', 'count', 0, NULL);

  INSERT INTO pricing.price_lists (tenant_id, id, owner_org_unit_id, code, name, currency_code, prices_include_tax)
  VALUES (v_tenant, v_pl, v_root, 'RETAIL', 'Retail ' || v_currency, v_currency, true);
  INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel, priority)
  VALUES (v_tenant, v_pl, v_root, 'any', 0);

  IF v_country.code = 'PH' THEN
    INSERT INTO pricing.discount_types (tenant_id, owner_org_unit_id, code, name, calc_method, default_value, base,
                                        tax_effect, is_statutory, excludes_promotions, capture_fields, fiscal_profile_id) VALUES
      (v_tenant, v_root, 'SC',  'Senior Citizen', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
       '[{"key":"id_no","label":"OSCA ID","required":true},{"key":"name","label":"Name","required":true}]', v_fiscal),
      (v_tenant, v_root, 'PWD', 'Person with Disability', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
       '[{"key":"id_no","label":"PWD ID","required":true},{"key":"name","label":"Name","required":true}]', v_fiscal);
  END IF;

  INSERT INTO sales.tender_types (tenant_id, code, name, kind, currency_code, opens_drawer, allows_change,
                                  is_foreign_currency, requires_reference, sort_order) VALUES
    (v_tenant, 'CASH',   'Cash',         'cash',         v_currency, true,  true,  false, false, 1),
    (v_tenant, 'CARD',   'Card',         'card',         NULL,       false, false, false, true,  2),
    (v_tenant, 'EWALLET', CASE WHEN v_country.code = 'PH' THEN 'GCash / Maya' ELSE 'E-wallet' END,
                                         'ewallet',      v_currency, false, false, false, true,  3),
    (v_tenant, 'GIFT',   'Gift card',    'gift_card',    v_currency, false, false, false, false, 4),
    (v_tenant, 'CREDIT', 'Store credit', 'store_credit', v_currency, false, false, false, false, 5);

  INSERT INTO inventory.reason_codes (tenant_id, code, name, direction) VALUES
    (v_tenant, 'DAMAGED', 'Damaged', 'out'), (v_tenant, 'EXPIRED', 'Expired', 'out'),
    (v_tenant, 'THEFT', 'Shrinkage / theft', 'out'), (v_tenant, 'FOUND', 'Found stock', 'in'),
    (v_tenant, 'OPENING', 'Opening balance', 'in'), (v_tenant, 'CORRECTION', 'Correction', 'both');

  INSERT INTO org.document_sequences (tenant_id, scope_type, scope_id, doc_type, prefix, padding, reset_policy, timezone)
  SELECT v_tenant, 'tenant', NULL, d.doc_type, d.prefix, 6, d.reset, v_tz
    FROM (VALUES ('customer','CUST-','never'), ('stock_adjustment','ADJ-','never'), ('stock_transfer','TRF-','never'),
                 ('stock_count','CNT-','never'), ('goods_receipt','GRN-','never'), ('supplier_return','SRT-','never'),
                 ('purchase_order','PO-','yearly')) d(doc_type, prefix, reset);

  INSERT INTO platform.tenant_settings (tenant_id, key, value) VALUES
    (v_tenant, 'pos.receipt_block_size', '500'), (v_tenant, 'pos.offline_max_hours', '72');

  -- optional first store + terminal --------------------------------------------
  IF p ? 'location' THEN
    v_loc_unit := uuidv7(); v_loc := uuidv7();
    INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name)
    VALUES (v_tenant, v_loc_unit, v_le_unit, 'location', upper(p #>> '{location,code}'), p #>> '{location,name}');
    INSERT INTO org.locations (tenant_id, id, org_unit_id, code, name, location_type, timezone, currency_code, tax_jurisdiction_id)
    VALUES (v_tenant, v_loc, v_loc_unit, upper(p #>> '{location,code}'), p #>> '{location,name}',
            COALESCE(p #>> '{location,location_type}', 'store'), v_tz, v_currency, v_juris);
    UPDATE iam.tenant_memberships SET default_location_id = v_loc WHERE tenant_id = v_tenant AND id = v_member;

    IF p ? 'terminal' THEN
      INSERT INTO org.terminals (tenant_id, location_id, code, name)
      VALUES (v_tenant, v_loc, upper(COALESCE(p #>> '{terminal,code}', 'POS-01')), COALESCE(p #>> '{terminal,name}', 'Lane 1'))
      RETURNING id INTO v_term;
      PERFORM org.ensure_terminal_sequences(v_term);
    END IF;
  ELSIF p ? 'terminal' THEN
    RAISE EXCEPTION 'a terminal needs a location';
  END IF;

  RETURN jsonb_build_object(
    'tenant_id', v_tenant, 'slug', v_slug, 'org_root_id', v_root, 'legal_entity_id', v_le,
    'owner_user_id', v_user, 'owner_created', v_user_new, 'owner_membership_id', v_member,
    'price_list_id', v_pl, 'location_id', v_loc, 'terminal_id', v_term, 'modules', to_jsonb(COALESCE(v_modules, '{}')));
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER IF EXISTS trg_plan_modules ON platform.tenant_features;
DROP TRIGGER IF EXISTS trg_plan_limit ON org.terminals;
DROP TRIGGER IF EXISTS trg_plan_limit ON org.locations;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform.provision_tenant(p jsonb)
RETURNS jsonb LANGUAGE plpgsql AS $$
DECLARE
  v_country   ref.countries;
  v_tenant    uuid := uuidv7();
  v_slug      text := lower(trim(p ->> 'slug'));
  v_code      text;
  v_currency  text;
  v_tz        text;
  v_plan      platform.plans;
  v_modules   text[];
  v_bad       text;
  v_owner     jsonb := p -> 'owner';
  v_user      uuid;
  v_user_new  boolean := false;
  v_root      uuid := uuidv7();
  v_le_unit   uuid := uuidv7();
  v_le        uuid := uuidv7();
  v_juris     uuid := uuidv7();
  v_tax_std   uuid := uuidv7();
  v_tax_ex    uuid := uuidv7();
  v_fiscal    uuid;
  v_vat       numeric;
  v_role_own  uuid;
  v_member    uuid := uuidv7();
  v_pl        uuid := uuidv7();
  v_loc_unit  uuid;
  v_loc       uuid;
  v_term      uuid;
BEGIN
  IF v_slug IS NULL OR v_slug !~ '^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$' THEN
    RAISE EXCEPTION 'slug must be 3-50 characters: lowercase letters, digits and hyphens';
  END IF;
  IF EXISTS (SELECT 1 FROM platform.tenants WHERE slug = v_slug::citext) THEN
    RAISE EXCEPTION 'slug "%" is already taken', v_slug;
  END IF;
  IF COALESCE(trim(p ->> 'name'), '') = '' THEN RAISE EXCEPTION 'name is required'; END IF;
  SELECT * INTO v_country FROM ref.countries WHERE code = upper(p ->> 'country_code');
  IF NOT FOUND THEN RAISE EXCEPTION 'unsupported country %', p ->> 'country_code'; END IF;
  IF v_owner IS NULL OR COALESCE(v_owner ->> 'email', '') = '' THEN RAISE EXCEPTION 'owner.email is required'; END IF;

  v_currency := COALESCE(upper(p ->> 'base_currency'), v_country.default_currency);
  v_tz       := COALESCE(p ->> 'timezone', v_country.default_timezone);
  v_code     := left(upper(replace(v_slug, '-', '_')), 30);

  -- plan + modules -------------------------------------------------------
  IF p ? 'plan_code' THEN
    SELECT * INTO v_plan FROM platform.plans WHERE code = (p ->> 'plan_code')::citext AND is_active;
    IF NOT FOUND THEN RAISE EXCEPTION 'unknown plan %', p ->> 'plan_code'; END IF;
  END IF;
  SELECT array_agg(DISTINCT m) INTO v_modules
    FROM unnest(COALESCE(v_plan.included_modules, '{}') ||
                COALESCE(ARRAY(SELECT jsonb_array_elements_text(p -> 'modules')), '{}')) m
   WHERE m <> 'retail_core';
  SELECT string_agg(m, ', ') INTO v_bad FROM unnest(v_modules) m
   WHERE NOT EXISTS (SELECT 1 FROM platform.modules WHERE code = m);
  IF v_bad IS NOT NULL THEN RAISE EXCEPTION 'unknown module(s): %', v_bad; END IF;

  -- tenant (platform level) ------------------------------------------------
  INSERT INTO platform.tenants (id, slug, name, status, country_code, base_currency, default_timezone, default_locale)
  VALUES (v_tenant, v_slug, trim(p ->> 'name'), COALESCE(p ->> 'status', 'trial'), v_country.code,
          v_currency, v_tz, COALESCE(p ->> 'locale', v_country.default_locale));

  -- From here on every default / trigger sees the new tenant.
  PERFORM set_config('app.tenant_id', v_tenant::text, true);
  PERFORM set_config('app.location_ids', '*', true);

  IF v_plan.id IS NOT NULL THEN
    INSERT INTO platform.tenant_subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end)
    VALUES (v_tenant, v_plan.id, CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial' THEN 'trialing' ELSE 'active' END,
            now(), now() + CASE WHEN COALESCE(p ->> 'status', 'trial') = 'trial' THEN interval '30 days' ELSE interval '1 month' END);
  END IF;
  INSERT INTO platform.tenant_features (tenant_id, module_code)
  SELECT v_tenant, m FROM unnest(v_modules) m;

  -- owner user (global) ------------------------------------------------------
  SELECT id INTO v_user FROM iam.users WHERE email = (v_owner ->> 'email')::citext;
  IF v_user IS NULL THEN
    INSERT INTO iam.users (email, display_name, password_hash, status)
    VALUES ((v_owner ->> 'email')::citext, COALESCE(v_owner ->> 'display_name', v_owner ->> 'email'),
            v_owner ->> 'password_hash', 'active')
    RETURNING id INTO v_user;
    v_user_new := true;
  END IF;

  -- org skeleton -----------------------------------------------------------
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name)
  VALUES (v_tenant, v_root, NULL, 'root', v_code, trim(p ->> 'name'));
  INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name, ownership_type)
  VALUES (v_tenant, v_le_unit, v_root, 'legal_entity', 'LE_MAIN',
          COALESCE(p #>> '{legal_entity,registered_name}', trim(p ->> 'name')), 'corporate');

  -- tax: one jurisdiction, standard + exempt categories ----------------------
  v_vat := COALESCE((p ->> 'vat_rate')::numeric,
                    CASE v_country.code WHEN 'PH' THEN 12 WHEN 'SG' THEN 9 WHEN 'ID' THEN 11 WHEN 'TH' THEN 7
                                        WHEN 'VN' THEN 10 WHEN 'AU' THEN 10 ELSE 0 END);
  INSERT INTO tax.jurisdictions (tenant_id, id, country_code, code, name)
  VALUES (v_tenant, v_juris, v_country.code, v_country.code, v_country.name);
  INSERT INTO tax.tax_categories (tenant_id, id, code, name) VALUES
    (v_tenant, v_tax_std, 'VATABLE', 'Standard rated'),
    (v_tenant, v_tax_ex,  'VAT_EXEMPT', 'Exempt');
  INSERT INTO tax.tax_rates (tenant_id, jurisdiction_id, tax_category_id, tax_code, name, rate, report_bucket, valid_from) VALUES
    (v_tenant, v_juris, v_tax_std, 'VAT', 'VAT ' || trim(to_char(v_vat, 'FM990.##')) || '%', v_vat, 'vatable', '2000-01-01'),
    (v_tenant, v_juris, v_tax_ex,  'VAT', 'VAT exempt', 0, 'vat_exempt', '2000-01-01');
  IF v_country.code = 'PH' THEN
    v_fiscal := uuidv7();
    INSERT INTO tax.fiscal_profiles (tenant_id, id, country_code, code, name, rules)
    VALUES (v_tenant, v_fiscal, 'PH', 'PH_BIR', 'Philippines BIR',
      '{"receipt_doc_type":"sales_invoice","receipt_reset":"never","requires_terminal_permit":true,
        "accumulated_grand_total":true,"x_reading":true,"z_reading":true,"void_requires_reason":true,
        "show_vat_breakdown":["vatable","vat_exempt","zero_rated","vat_amount"]}');
  END IF;

  INSERT INTO org.legal_entities (tenant_id, id, org_unit_id, registered_name, tax_id, is_vat_registered,
                                  country_code, functional_currency, fiscal_profile_id)
  VALUES (v_tenant, v_le, v_le_unit, COALESCE(p #>> '{legal_entity,registered_name}', trim(p ->> 'name')),
          p #>> '{legal_entity,tax_id}', COALESCE((p #>> '{legal_entity,is_vat_registered}')::boolean, v_vat > 0),
          v_country.code, v_currency, v_fiscal);

  -- roles ---------------------------------------------------------------------
  INSERT INTO iam.roles (tenant_id, code, name, is_system)
  VALUES (v_tenant, 'owner', 'Owner', true) RETURNING id INTO v_role_own;
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT v_tenant, v_role_own, code FROM iam.permissions;

  WITH r(code, name, perms) AS (VALUES
    ('manager', 'Store manager', ARRAY['sales.sell','sales.view','sales.void','sales.refund','sales.discount_manual',
       'sales.price_override','cash.open_close','cash.pay_in_out','fiscal.reading','catalog.view','crm.view','crm.manage',
       'inventory.view','inventory.adjust','inventory.transfer','inventory.count','purchasing.manage','purchasing.receive',
       'loyalty.manage','stored_value.manage','reports.view','fnb.serve','fnb.kitchen','fnb.manage']),
    ('cashier', 'Cashier', ARRAY['sales.sell','cash.open_close','catalog.view','crm.view']),
    ('server',  'Server',  ARRAY['fnb.serve','sales.sell','cash.open_close','catalog.view','crm.view']),
    ('kitchen', 'Kitchen', ARRAY['fnb.kitchen']),
    ('stock_clerk', 'Stock clerk', ARRAY['inventory.view','inventory.adjust','inventory.transfer','inventory.count',
       'purchasing.receive','catalog.view'])),
  ins AS (
    INSERT INTO iam.roles (tenant_id, code, name, is_system)
    SELECT v_tenant, r.code, r.name, true FROM r RETURNING id, code)
  INSERT INTO iam.role_permissions (tenant_id, role_id, permission_code)
  SELECT v_tenant, ins.id, perm
    FROM ins JOIN r ON r.code = ins.code::text, unnest(r.perms) perm
   WHERE EXISTS (SELECT 1 FROM iam.permissions WHERE code = perm);

  INSERT INTO iam.tenant_memberships (tenant_id, id, user_id, employee_code)
  VALUES (v_tenant, v_member, v_user, 'OWNER');
  INSERT INTO iam.membership_roles (tenant_id, membership_id, role_id, org_unit_id)
  VALUES (v_tenant, v_member, v_role_own, v_root);

  -- catalog / pricing / sales defaults ------------------------------------------
  INSERT INTO catalog.uoms (tenant_id, code, name, uom_class, decimals, class_factor) VALUES
    (v_tenant, 'PCS', 'Piece', 'count', 0, 1),
    (v_tenant, 'KG', 'Kilogram', 'weight', 3, 1000),
    (v_tenant, 'G', 'Gram', 'weight', 0, 1),
    (v_tenant, 'L', 'Litre', 'volume', 3, 1000),
    (v_tenant, 'ML', 'Millilitre', 'volume', 0, 1),
    (v_tenant, 'BOX', 'Box', 'count', 0, NULL);

  INSERT INTO pricing.price_lists (tenant_id, id, owner_org_unit_id, code, name, currency_code, prices_include_tax)
  VALUES (v_tenant, v_pl, v_root, 'RETAIL', 'Retail ' || v_currency, v_currency, true);
  INSERT INTO pricing.price_list_assignments (tenant_id, price_list_id, org_unit_id, channel, priority)
  VALUES (v_tenant, v_pl, v_root, 'any', 0);

  IF v_country.code = 'PH' THEN
    INSERT INTO pricing.discount_types (tenant_id, owner_org_unit_id, code, name, calc_method, default_value, base,
                                        tax_effect, is_statutory, excludes_promotions, capture_fields, fiscal_profile_id) VALUES
      (v_tenant, v_root, 'SC',  'Senior Citizen', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
       '[{"key":"id_no","label":"OSCA ID","required":true},{"key":"name","label":"Name","required":true}]', v_fiscal),
      (v_tenant, v_root, 'PWD', 'Person with Disability', 'percent', 20, 'price_excl_tax', 'vat_exempt', true, true,
       '[{"key":"id_no","label":"PWD ID","required":true},{"key":"name","label":"Name","required":true}]', v_fiscal);
  END IF;

  INSERT INTO sales.tender_types (tenant_id, code, name, kind, currency_code, opens_drawer, allows_change,
                                  is_foreign_currency, requires_reference, sort_order) VALUES
    (v_tenant, 'CASH',   'Cash',         'cash',         v_currency, true,  true,  false, false, 1),
    (v_tenant, 'CARD',   'Card',         'card',         NULL,       false, false, false, true,  2),
    (v_tenant, 'EWALLET', CASE WHEN v_country.code = 'PH' THEN 'GCash / Maya' ELSE 'E-wallet' END,
                                         'ewallet',      v_currency, false, false, false, true,  3),
    (v_tenant, 'GIFT',   'Gift card',    'gift_card',    v_currency, false, false, false, false, 4),
    (v_tenant, 'CREDIT', 'Store credit', 'store_credit', v_currency, false, false, false, false, 5);

  INSERT INTO inventory.reason_codes (tenant_id, code, name, direction) VALUES
    (v_tenant, 'DAMAGED', 'Damaged', 'out'), (v_tenant, 'EXPIRED', 'Expired', 'out'),
    (v_tenant, 'THEFT', 'Shrinkage / theft', 'out'), (v_tenant, 'FOUND', 'Found stock', 'in'),
    (v_tenant, 'OPENING', 'Opening balance', 'in'), (v_tenant, 'CORRECTION', 'Correction', 'both');

  INSERT INTO org.document_sequences (tenant_id, scope_type, scope_id, doc_type, prefix, padding, reset_policy, timezone)
  SELECT v_tenant, 'tenant', NULL, d.doc_type, d.prefix, 6, d.reset, v_tz
    FROM (VALUES ('customer','CUST-','never'), ('stock_adjustment','ADJ-','never'), ('stock_transfer','TRF-','never'),
                 ('stock_count','CNT-','never'), ('goods_receipt','GRN-','never'), ('supplier_return','SRT-','never'),
                 ('purchase_order','PO-','yearly')) d(doc_type, prefix, reset);

  INSERT INTO platform.tenant_settings (tenant_id, key, value) VALUES
    (v_tenant, 'pos.receipt_block_size', '500'), (v_tenant, 'pos.offline_max_hours', '72');

  -- optional first store + terminal --------------------------------------------
  IF p ? 'location' THEN
    v_loc_unit := uuidv7(); v_loc := uuidv7();
    INSERT INTO org.org_units (tenant_id, id, parent_id, unit_type, code, name)
    VALUES (v_tenant, v_loc_unit, v_le_unit, 'location', upper(p #>> '{location,code}'), p #>> '{location,name}');
    INSERT INTO org.locations (tenant_id, id, org_unit_id, code, name, location_type, timezone, currency_code, tax_jurisdiction_id)
    VALUES (v_tenant, v_loc, v_loc_unit, upper(p #>> '{location,code}'), p #>> '{location,name}',
            COALESCE(p #>> '{location,location_type}', 'store'), v_tz, v_currency, v_juris);
    UPDATE iam.tenant_memberships SET default_location_id = v_loc WHERE tenant_id = v_tenant AND id = v_member;

    IF p ? 'terminal' THEN
      INSERT INTO org.terminals (tenant_id, location_id, code, name)
      VALUES (v_tenant, v_loc, upper(COALESCE(p #>> '{terminal,code}', 'POS-01')), COALESCE(p #>> '{terminal,name}', 'Lane 1'))
      RETURNING id INTO v_term;
      PERFORM org.ensure_terminal_sequences(v_term);
    END IF;
  ELSIF p ? 'terminal' THEN
    RAISE EXCEPTION 'a terminal needs a location';
  END IF;

  RETURN jsonb_build_object(
    'tenant_id', v_tenant, 'slug', v_slug, 'org_root_id', v_root, 'legal_entity_id', v_le,
    'owner_user_id', v_user, 'owner_created', v_user_new, 'owner_membership_id', v_member,
    'price_list_id', v_pl, 'location_id', v_loc, 'terminal_id', v_term, 'modules', to_jsonb(COALESCE(v_modules, '{}')));
END $$;
-- +goose StatementEnd
DROP FUNCTION IF EXISTS platform.run_subscription_lifecycle();
DROP FUNCTION IF EXISTS platform.record_subscription_payment(uuid, numeric, text, integer, text, text, timestamptz, text, uuid);
DROP FUNCTION IF EXISTS platform.reactivate_subscription(uuid, timestamptz, uuid);
DROP FUNCTION IF EXISTS platform.cancel_subscription(uuid, boolean, text, uuid);
DROP FUNCTION IF EXISTS platform.extend_subscription(uuid, timestamptz, text, uuid);
DROP FUNCTION IF EXISTS platform.change_plan(uuid, text, text, timestamptz, uuid);
DROP FUNCTION IF EXISTS platform.set_billing_suspension(uuid, boolean, text);
DROP FUNCTION IF EXISTS platform.log_subscription_event(uuid, uuid, text, text, text, jsonb, uuid);
DROP FUNCTION IF EXISTS platform.tg_enforce_plan_modules();
DROP FUNCTION IF EXISTS platform.tg_enforce_plan_limit();
DROP FUNCTION IF EXISTS platform.usage_count(uuid, text);
DROP FUNCTION IF EXISTS platform.allowed_modules(uuid);
DROP FUNCTION IF EXISTS platform.effective_limits(uuid);
DROP FUNCTION IF EXISTS platform.live_subscription(uuid);
DROP FUNCTION IF EXISTS platform.period_interval(text, integer);
DROP TABLE IF EXISTS platform.subscription_payments, platform.subscription_events;
ALTER TABLE platform.tenants DROP COLUMN IF EXISTS suspended_reason;
ALTER TABLE platform.tenant_subscriptions
  DROP COLUMN IF EXISTS price, DROP COLUMN IF EXISTS currency_code, DROP COLUMN IF EXISTS billing_period,
  DROP COLUMN IF EXISTS addon_modules, DROP COLUMN IF EXISTS limit_overrides, DROP COLUMN IF EXISTS cancel_at_period_end,
  DROP COLUMN IF EXISTS cancelled_at, DROP COLUMN IF EXISTS cancel_reason, DROP COLUMN IF EXISTS notes;
DROP TRIGGER IF EXISTS trg_touch_row ON platform.plans;
ALTER TABLE platform.plans
  DROP COLUMN IF EXISTS price, DROP COLUMN IF EXISTS currency_code, DROP COLUMN IF EXISTS billing_period,
  DROP COLUMN IF EXISTS trial_days, DROP COLUMN IF EXISTS grace_days, DROP COLUMN IF EXISTS description,
  DROP COLUMN IF EXISTS updated_at, DROP COLUMN IF EXISTS updated_by, DROP COLUMN IF EXISTS version;
