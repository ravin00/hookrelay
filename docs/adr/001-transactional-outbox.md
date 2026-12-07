# ADR-001: Transactional outbox in PostgreSQL

- Status: Accepted
- Date: 2026-12-04
- Phase: 1 (roadmap ID 002)

## Context

HookRelay must never lose an accepted event. Ingest receives an event and must fan it out to every
active endpoint of the tenant, exactly once per endpoint, even if the process crashes immediately after
accepting. Delivery is asynchronous and may be retried for a long time. We need the "accept" and the
"intent to deliver" to be atomic with respect to each other and durable.

## Decision

Write the event and one **outbox** row per active endpoint in a **single database transaction**. The
outbox row is the unit of delivery; a separate dispatcher process later claims pending rows and delivers
them. State lives in Postgres (the single source of truth for Phase 1):

- `events` — the accepted event. `UNIQUE (tenant_id, idempotency_key)` makes ingest idempotent.
- `outbox` — one row per (event, endpoint), `UNIQUE (event_id, endpoint_id)` so fan-out can't duplicate.
  `status ∈ {pending, delivered, dead}` with CHECK constraints tying each terminal state to its
  timestamp. A **partial index** `(next_attempt_at) WHERE status = 'pending'` backs the claim query.
- `attempts` — one row per delivery try, `UNIQUE (outbox_id, attempt_no)`, for audit and retry safety.

Because the event and its outbox rows commit together, a crash can never leave an accepted event with no
delivery intent. The dispatcher (PR-05) claims rows with `FOR UPDATE SKIP LOCKED` + a lease, giving
at-least-once delivery; receivers dedupe on the event id.

**DLQ is a state, not a table:** a row that exhausts retries becomes `status = 'dead'` (ADR-002). Replay
(Phase 3) flips the state back.

## Consequences

- Strong durability with one storage system — no message broker to operate or lose in Phase 1.
- At-least-once (not exactly-once): duplicates are possible on crash between deliver and status update;
  consumers must dedupe. Accepted.
- The claim query's throughput is bounded by Postgres. Fine at Phase 1 scale; Redis Streams relieve this
  in Phase 3 (ADR-009), with Postgres staying the source of truth.
- Polling the partial index has a small constant cost even when idle. Acceptable; a `LISTEN/NOTIFY`
  wake-up hint is an optional later optimization.

## Alternatives rejected

- **Fire-and-forget goroutine after accepting** — loses events on crash. The whole point is to not do this.
- **Redis-only queue** as the source of truth — not durable enough for "never lose an event"; Redis is
  introduced later only as derived, rebuildable state.
- **CDC / Debezium on the events table** — extra infrastructure and operational surface for no Phase 1 benefit.
- **Kafka** — heavy to run on a laptop; revisit only if Postgres throughput becomes the proven bottleneck.

## Revisit when

- Claim-query contention shows up under load testing (→ ADR-009 Redis Streams relay).
- Sustained ingest rate approaches what a single Postgres can commit.
