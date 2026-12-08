-- =============================================================================
-- PLATFORM SEED (local/dev) — run after 02_operational_seed.sql (needs 00022).
-- Console admins and a second plan. Passwords are placeholders: set them with
-- the hash-password utility (dev) or `go run ./cmd/platform-admin` (servers).
-- =============================================================================
\set ON_ERROR_STOP on
\connect - app_platform

INSERT INTO platform.plans (id, code, name, limits, included_modules) VALUES
  ('e0000000-0000-7000-8000-000000000002', 'starter', 'Starter',
   '{"max_locations":3,"max_terminals":6}', '{retail_core,loyalty,fiscal_ph_bir}')
ON CONFLICT (code) DO NOTHING;

INSERT INTO iam.users (id, email, display_name, password_hash) VALUES
  ('c0000000-0000-7000-8000-0000000000a1', 'admin@platform.test',   'Paula Platform', 'argon2id$placeholder'),
  ('c0000000-0000-7000-8000-0000000000a2', 'support@platform.test', 'Sam Support',    'argon2id$placeholder')
ON CONFLICT (id) DO NOTHING;

INSERT INTO platform.platform_admins (user_id, role) VALUES
  ('c0000000-0000-7000-8000-0000000000a1', 'super_admin'),
  ('c0000000-0000-7000-8000-0000000000a2', 'support')
ON CONFLICT (user_id) DO NOTHING;

-- Plan prices (local/dev values).
UPDATE platform.plans SET price = 1499, description = 'Single brand, up to 3 sites' WHERE code = 'starter';
UPDATE platform.plans SET price = 4999, description = 'Multi-site and franchise'   WHERE code = 'growth';

-- Demo tenant on "growth" (seed 01 created the plan only). It also uses
-- loyalty and serial tracking, which growth does not include: add-ons.
INSERT INTO platform.tenant_subscriptions (tenant_id, plan_id, status, current_period_start, current_period_end,
                                           price, currency_code, billing_period, addon_modules)
SELECT 'aaaaaaaa-0000-7000-8000-000000000001', p.id, 'active', now(), now() + interval '1 year',
       p.price, p.currency_code, p.billing_period, '{loyalty,serial_tracking}'
  FROM platform.plans p
 WHERE p.code = 'growth'
   AND NOT EXISTS (SELECT 1 FROM platform.tenant_subscriptions
                    WHERE tenant_id = 'aaaaaaaa-0000-7000-8000-000000000001' AND status IN ('trialing','active','past_due'));
