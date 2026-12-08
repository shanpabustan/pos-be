-- Run daily from cron AS THE TABLE OWNER (app_owner):
--   psql -U app_owner -d posmms -f scripts/partition_maintenance.sql
-- Creates the next 3 monthly partitions of every partitioned table.
-- Retention (optional, archive first): detach partitions older than N months, e.g.
--   SELECT app.detach_partitions_older_than('integration.webhook_deliveries', 6);
--   SELECT app.detach_partitions_older_than('audit.audit_log', 24);
SELECT app.run_partition_maintenance(3) AS partitions_created;
