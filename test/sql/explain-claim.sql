-- PR-01 verify: the dispatcher claim query must use the partial index, not a Seq Scan.
-- Seeds ~20k pending outbox rows, ANALYZEs, then EXPLAINs the claim query. Rolls back.
--   docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U hookrelay -d hookrelay < test/sql/explain-claim.sql

BEGIN;

INSERT INTO tenants (id, name) VALUES
    ('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'bench');
INSERT INTO endpoints (id, tenant_id, url, secret) VALUES
    ('bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb', 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 'https://x.test', 's');

INSERT INTO events (id, tenant_id, type, payload, idempotency_key)
SELECT gen_random_uuid(), 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa', 't', '{}', 'k' || g
FROM generate_series(1, 20000) AS g;

-- one outbox row per event; spread next_attempt_at so the index is selective
INSERT INTO outbox (event_id, endpoint_id, next_attempt_at)
SELECT e.id, 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
       now() + (random() * interval '10 minutes') - interval '5 minutes'
FROM events e;

ANALYZE outbox;

EXPLAIN (ANALYZE, BUFFERS)
SELECT id
FROM outbox
WHERE status = 'pending' AND next_attempt_at <= now()
ORDER BY next_attempt_at
FOR UPDATE SKIP LOCKED
LIMIT 100;

ROLLBACK;
