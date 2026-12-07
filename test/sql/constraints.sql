-- Proves every schema guard rejects bad data. Run with:
--   make sql-smoke          (psql -v ON_ERROR_STOP=1 ... < this file)
-- Each block performs a bad insert that MUST fail; if it succeeds, the block
-- RAISE EXCEPTIONs and ON_ERROR_STOP aborts the run. Everything runs inside one
-- transaction that is rolled back at the end, so the DB is left untouched.

BEGIN;

-- seed one valid row in each table to test uniqueness / FK against
INSERT INTO tenants (id, name) VALUES
    ('11111111-1111-1111-1111-111111111111', 'acme');
INSERT INTO endpoints (id, tenant_id, url, secret) VALUES
    ('22222222-2222-2222-2222-222222222222', '11111111-1111-1111-1111-111111111111', 'https://x.test', 's');
INSERT INTO events (id, tenant_id, type, payload, idempotency_key) VALUES
    ('33333333-3333-3333-3333-333333333333', '11111111-1111-1111-1111-111111111111', 't', '{}', 'k1');
INSERT INTO outbox (id, event_id, endpoint_id) VALUES
    ('44444444-4444-4444-4444-444444444444',
     '33333333-3333-3333-3333-333333333333',
     '22222222-2222-2222-2222-222222222222');
INSERT INTO attempts (outbox_id, attempt_no) VALUES
    ('44444444-4444-4444-4444-444444444444', 1);

-- helper: run a bad insert, expect it to fail, shout if it does not
CREATE OR REPLACE FUNCTION pg_temp.must_fail(label text, stmt text) RETURNS void AS $$
BEGIN
    EXECUTE stmt;
    RAISE EXCEPTION 'GUARD NOT ENFORCED: %', label;
EXCEPTION
    WHEN unique_violation OR check_violation OR not_null_violation OR foreign_key_violation THEN
        RAISE NOTICE 'OK: % rejected (%)', label, SQLERRM;
END;
$$ LANGUAGE plpgsql;

SELECT pg_temp.must_fail(
    'events UNIQUE(tenant_id, idempotency_key)',
    $q$INSERT INTO events (tenant_id, type, payload, idempotency_key)
       VALUES ('11111111-1111-1111-1111-111111111111','t','{}','k1')$q$);

SELECT pg_temp.must_fail(
    'outbox UNIQUE(event_id, endpoint_id)',
    $q$INSERT INTO outbox (event_id, endpoint_id)
       VALUES ('33333333-3333-3333-3333-333333333333','22222222-2222-2222-2222-222222222222')$q$);

SELECT pg_temp.must_fail(
    'attempts UNIQUE(outbox_id, attempt_no)',
    $q$INSERT INTO attempts (outbox_id, attempt_no)
       VALUES ('44444444-4444-4444-4444-444444444444', 1)$q$);

SELECT pg_temp.must_fail(
    'outbox status CHECK (invalid value)',
    $q$INSERT INTO outbox (event_id, endpoint_id, status)
       VALUES ('33333333-3333-3333-3333-333333333333','22222222-2222-2222-2222-222222222222','bogus')$q$);

SELECT pg_temp.must_fail(
    'outbox delivered without delivered_at',
    $q$INSERT INTO outbox (event_id, endpoint_id, status)
       VALUES ('33333333-3333-3333-3333-333333333333','22222222-2222-2222-2222-222222222222','delivered')$q$);

SELECT pg_temp.must_fail(
    'outbox pending with delivered_at set',
    $q$INSERT INTO outbox (event_id, endpoint_id, delivered_at)
       VALUES ('33333333-3333-3333-3333-333333333333','22222222-2222-2222-2222-222222222222', now())$q$);

SELECT pg_temp.must_fail(
    'endpoints FK tenant_id',
    $q$INSERT INTO endpoints (tenant_id, url, secret)
       VALUES ('00000000-0000-0000-0000-000000000000','https://x.test','s')$q$);

ROLLBACK;
