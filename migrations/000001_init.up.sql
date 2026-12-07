BEGIN;

-- gen_random_uuid() is built into PostgreSQL 13+ (no pgcrypto extension needed).

CREATE TABLE tenants (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE endpoints (
    id                uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         uuid        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    url               text        NOT NULL,
    secret            text        NOT NULL,
    -- rotation overlap (used from PR-08): previous secret still verifies until it expires
    secret_previous   text,
    secret_expires_at timestamptz,
    active            boolean     NOT NULL DEFAULT true,  -- soft delete: false stops new outbox rows
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX endpoints_tenant_idx ON endpoints (tenant_id);

CREATE TABLE events (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       uuid        NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    type            text        NOT NULL,
    payload         jsonb       NOT NULL,
    idempotency_key text        NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- same key + same tenant => same event (idempotent ingest, PR-03)
    UNIQUE (tenant_id, idempotency_key)
);

CREATE TABLE outbox (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id        uuid        NOT NULL REFERENCES events(id)    ON DELETE CASCADE,
    endpoint_id     uuid        NOT NULL REFERENCES endpoints(id) ON DELETE CASCADE,
    status          text        NOT NULL DEFAULT 'pending',
    attempt_no      integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    locked_until    timestamptz,                 -- lease held by a dispatcher (PR-05)
    delivered_at    timestamptz,
    dead_at         timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    -- exactly one outbox row per (event, endpoint): fan-out is idempotent
    UNIQUE (event_id, endpoint_id),
    CONSTRAINT outbox_status_valid     CHECK (status IN ('pending', 'delivered', 'dead')),
    -- status and its timestamp must agree, both directions
    CONSTRAINT outbox_delivered_stamp  CHECK ((status = 'delivered') = (delivered_at IS NOT NULL)),
    CONSTRAINT outbox_dead_stamp       CHECK ((status = 'dead')      = (dead_at      IS NOT NULL))
);
-- the dispatcher's claim query: WHERE status='pending' ORDER BY next_attempt_at ... SKIP LOCKED
CREATE INDEX outbox_claim_idx ON outbox (next_attempt_at) WHERE status = 'pending';

CREATE TABLE attempts (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    outbox_id     uuid        NOT NULL REFERENCES outbox(id) ON DELETE CASCADE,
    attempt_no    integer     NOT NULL,
    response_code integer,                       -- null for connect/timeout failures
    error_class   text,                          -- null on success
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- one row per delivery try; makes retries idempotent and auditable
    UNIQUE (outbox_id, attempt_no)
);
CREATE INDEX attempts_outbox_idx ON attempts (outbox_id);

COMMIT;
