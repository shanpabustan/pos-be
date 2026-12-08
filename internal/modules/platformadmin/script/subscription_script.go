package script

// Subscription control, usage, tenant settings and the dashboard. Platform
// pool (BYPASSRLS): every statement filters by tenant explicitly.

// ---------------------------------------------------------------- plans --

const UpdatePlan = `
UPDATE platform.plans
   SET name = COALESCE(?, name), description = COALESCE(?, description), price = COALESCE(?, price),
       currency_code = COALESCE(?, currency_code), billing_period = COALESCE(?, billing_period),
       trial_days = COALESCE(?, trial_days), grace_days = COALESCE(?, grace_days),
       limits = COALESCE(?::jsonb, limits), included_modules = COALESCE(?::text[], included_modules),
       is_active = COALESCE(?, is_active)
 WHERE id = ? AND version = ? RETURNING id`

const PlanExists = `SELECT EXISTS (SELECT 1 FROM platform.plans WHERE id = ?)`

// --------------------------------------------------------- subscriptions --

const subscriptionCols = `
SELECT s.id, s.tenant_id, t.slug::text AS tenant_slug, t.name AS tenant_name, t.status AS tenant_status,
       s.plan_id, p.code::text AS plan_code, p.name AS plan_name, s.status,
       s.current_period_start, s.current_period_end,
       CASE WHEN s.status = 'past_due' THEN s.current_period_end + make_interval(days => p.grace_days) END AS grace_ends_at,
       s.price, s.currency_code, s.billing_period, s.addon_modules, s.limit_overrides,
       s.cancel_at_period_end, s.cancelled_at, s.cancel_reason, s.notes, s.created_at
  FROM platform.tenant_subscriptions s
  JOIN platform.tenants t ON t.id = s.tenant_id
  JOIN platform.plans p ON p.id = s.plan_id`

const TenantSubscriptions = subscriptionCols + ` WHERE s.tenant_id = ? ORDER BY s.created_at DESC LIMIT 50`

const ListSubscriptions = subscriptionCols + `
 WHERE (?::text IS NULL OR (? = 'live' AND s.status IN ('trialing','active','past_due')) OR s.status = ?)
   AND (?::text IS NULL OR p.code = ?::citext)
   AND (?::int IS NULL OR (s.status IN ('trialing','active','past_due')
                           AND s.current_period_end < now() + make_interval(days => ?::int)))
 ORDER BY s.current_period_end, t.name
 LIMIT ? OFFSET ?`

const SubscriptionEvents = `
SELECT e.id, e.subscription_id, e.event, e.from_status, e.to_status, e.details, e.actor_user_id,
       u.email::text AS actor_email, e.created_at
  FROM platform.subscription_events e
  LEFT JOIN iam.users u ON u.id = e.actor_user_id
 WHERE e.tenant_id = ? ORDER BY e.created_at DESC LIMIT 200`

const Payments = `
SELECT p.id, p.subscription_id, p.amount, p.currency_code, p.periods, p.period_start, p.period_end, p.method,
       p.reference, p.paid_at, p.recorded_by, u.email::text AS recorded_by_email, p.notes
  FROM platform.subscription_payments p
  LEFT JOIN iam.users u ON u.id = p.recorded_by
 WHERE p.tenant_id = ? ORDER BY p.paid_at DESC
 LIMIT ? OFFSET ?`

const ExtendSubscription = `SELECT platform.extend_subscription(?, ?, ?, ?) AS id`
const CancelSubscription = `SELECT platform.cancel_subscription(?, ?, ?, ?) AS id`
const ReactivateSubscription = `SELECT platform.reactivate_subscription(?, ?::timestamptz, ?) AS id`
const RecordPayment = `SELECT platform.record_subscription_payment(?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), NULLIF(?, ''),
                                                               ?::timestamptz, NULLIF(?, ''), ?) AS id`

const LiveSubscriptionID = `SELECT id FROM platform.tenant_subscriptions
 WHERE tenant_id = ? AND status IN ('trialing','active','past_due') ORDER BY created_at DESC LIMIT 1`

const SetLimits = `
UPDATE platform.tenant_subscriptions
   SET limit_overrides = ?::jsonb, addon_modules = COALESCE(?::text[], addon_modules), notes = COALESCE(?, notes)
 WHERE tenant_id = ? AND id = ?`

const CurrentOverrides = `SELECT limit_overrides FROM platform.tenant_subscriptions WHERE tenant_id = ? AND id = ?`

const LogEvent = `SELECT platform.log_subscription_event(?, ?, ?, NULL, NULL, ?::jsonb, ?)`

const ModuleExists = `SELECT count(*) FROM platform.modules WHERE code = ANY (?::text[]) AND NOT is_core`

// ------------------------------------------------------------------ usage --

const Usage = `
SELECT platform.effective_limits(t.id) AS limits,
       platform.usage_count(t.id, 'locations') AS locations,
       platform.usage_count(t.id, 'terminals') AS terminals,
       platform.usage_count(t.id, 'staff') AS staff,
       (SELECT count(*) FROM iam.terminal_devices d WHERE d.tenant_id = t.id AND d.revoked_at IS NULL) AS paired_devices,
       (SELECT count(*) FROM catalog.products p WHERE p.tenant_id = t.id AND p.status = 'active') AS products,
       ARRAY(SELECT f.module_code FROM platform.tenant_features f WHERE f.tenant_id = t.id AND f.is_enabled
              ORDER BY 1) AS enabled,
       COALESCE(platform.allowed_modules(t.id), '{}') AS allowed,
       platform.allowed_modules(t.id) IS NOT NULL AS has_allowed,
       (SELECT max(s.created_at) FROM sales.sales s WHERE s.tenant_id = t.id) AS last_sale_at,
       (SELECT max(d.last_seen_at) FROM iam.terminal_devices d WHERE d.tenant_id = t.id) AS last_device_seen_at
  FROM platform.tenants t WHERE t.id = ?`

const UsageSales = `
SELECT w.win AS "window", s.base_currency AS currency_code, count(*) AS count, COALESCE(sum(s.total_base), 0) AS total
  FROM (VALUES ('today', 0), ('30d', 29)) w(win, days)
  JOIN sales.sales s ON s.tenant_id = ? AND s.status = 'completed'
                    AND s.business_date >= current_date - w.days
 GROUP BY w.win, s.base_currency
 ORDER BY w.win DESC, s.base_currency`

// --------------------------------------------------------------- settings --

const TenantSettings = `SELECT key, value, updated_at FROM platform.tenant_settings WHERE tenant_id = ? ORDER BY key`

const UpsertSetting = `
INSERT INTO platform.tenant_settings (tenant_id, key, value) VALUES (?, ?, ?::jsonb)
ON CONFLICT (tenant_id, key) DO UPDATE SET value = EXCLUDED.value
RETURNING key, value, updated_at`

const DeleteSetting = `DELETE FROM platform.tenant_settings WHERE tenant_id = ? AND key = ?`

// -------------------------------------------------------------- dashboard --

const SubscriptionCounts = `SELECT status, count(*) AS n FROM platform.tenant_subscriptions
 WHERE status IN ('trialing','active','past_due')
    OR (status IN ('cancelled','expired') AND NOT EXISTS (
          SELECT 1 FROM platform.tenant_subscriptions l WHERE l.tenant_id = tenant_subscriptions.tenant_id
             AND l.status IN ('trialing','active','past_due')))
 GROUP BY status`

const ByPlan = `
SELECT p.code::text AS plan_code, p.name AS plan_name, count(s.id) AS tenants
  FROM platform.plans p
  LEFT JOIN platform.tenant_subscriptions s ON s.plan_id = p.id AND s.status IN ('trialing','active','past_due')
 GROUP BY p.code, p.name ORDER BY tenants DESC, p.code`

const NewThisMonth = `SELECT count(*) FROM platform.tenants WHERE created_at >= date_trunc('month', now())`

const MRR = `
SELECT currency_code, sum(CASE billing_period WHEN 'yearly' THEN price / 12 ELSE price END)::numeric(14,2) AS amount,
       count(*) AS count
  FROM platform.tenant_subscriptions
 WHERE status = 'active' AND price IS NOT NULL AND NOT cancel_at_period_end
 GROUP BY currency_code ORDER BY currency_code`

const Paid30d = `
SELECT currency_code, sum(amount) AS amount, count(*) AS count FROM platform.subscription_payments
 WHERE paid_at > now() - interval '30 days' GROUP BY currency_code ORDER BY currency_code`

const Sales30d = `
SELECT base_currency AS currency_code, sum(total_base) AS amount, count(*) AS count FROM sales.sales
 WHERE status = 'completed' AND business_date >= current_date - 29 GROUP BY base_currency ORDER BY base_currency`

const briefCols = `
SELECT t.id AS tenant_id, t.slug::text AS slug, t.name, p.code::text AS plan_code, s.status, s.current_period_end,
       s.price, s.currency_code, (s.current_period_end::date - current_date) AS days_to_end
  FROM platform.tenant_subscriptions s
  JOIN platform.tenants t ON t.id = s.tenant_id
  JOIN platform.plans p ON p.id = s.plan_id`

const TrialsEnding = briefCols + `
 WHERE s.status = 'trialing' AND s.current_period_end < now() + interval '7 days'
 ORDER BY s.current_period_end LIMIT 50`

const RenewalsDue = briefCols + `
 WHERE s.status = 'active' AND s.current_period_end < now() + interval '7 days'
 ORDER BY s.current_period_end LIMIT 50`

const PastDue = briefCols + ` WHERE s.status = 'past_due' ORDER BY s.current_period_end LIMIT 50`
