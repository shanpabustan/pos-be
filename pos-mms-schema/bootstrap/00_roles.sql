-- =============================================================================
-- Cluster bootstrap (run ONCE per cluster as a superuser, NOT a goose migration)
-- Roles are cluster-level objects, so they live outside the migration stream.
-- =============================================================================
--   app_owner    : owns all objects, runs migrations. Owner => not subject to
--                  RLS (we ENABLE, not FORCE, RLS). Never used by the API.
--   app_user     : what the Go API / workers connect as. NOBYPASSRLS.
--   app_readonly : reporting / read replica users. Also subject to RLS.
--   app_platform : internal platform/back-office service. BYPASSRLS (cross-
--                  tenant ops: provisioning, billing, support tooling).
-- Replace passwords via your secret manager; these are placeholders.

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_owner') THEN
    CREATE ROLE app_owner LOGIN PASSWORD 'change-me-owner' NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_user') THEN
    CREATE ROLE app_user LOGIN PASSWORD 'change-me-user' NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_readonly') THEN
    CREATE ROLE app_readonly LOGIN PASSWORD 'change-me-ro' NOBYPASSRLS;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_platform') THEN
    CREATE ROLE app_platform LOGIN PASSWORD 'change-me-platform' BYPASSRLS;
  END IF;
END $$;

-- Create the database owned by app_owner (run separately if needed):
--   CREATE DATABASE posmms OWNER app_owner;
