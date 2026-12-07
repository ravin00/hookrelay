BEGIN;

-- drop in reverse FK order
DROP TABLE IF EXISTS attempts;
DROP TABLE IF EXISTS outbox;
DROP TABLE IF EXISTS events;
DROP TABLE IF EXISTS endpoints;
DROP TABLE IF EXISTS tenants;

COMMIT;
