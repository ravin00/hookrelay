# HookRelay

A webhook relay that never loses an accepted event. `POST /api/v1/events` writes the event and its
per-endpoint **outbox** rows in one Postgres transaction; a dispatcher then claims outbox rows
(`FOR UPDATE SKIP LOCKED`) and delivers HMAC-signed, SSRF-safe webhooks with exponential backoff,
marking a row `dead` after the maximum attempts.

Status: **Phase 1 (v0.1, Local Core)** — laptop-only, Docker Compose + Postgres. No Redis/K8s yet.

## Run locally

```bash
cp .env.example .env
make up          # start Postgres on 127.0.0.1:5432, wait for healthy
make migrate-up  # apply migrations/
make sql-smoke   # prove the schema guards reject bad data
make psql        # poke around
```

`make help` lists all targets. `make nuke` tears down and deletes the data volume.

## Layout (Phase 1)

| Path | What |
|---|---|
| `migrations/` | golang-migrate SQL (schema source of truth) |
| `test/sql/` | constraint-guard + EXPLAIN checks |
| `internal/` | config, storage, ingest, signing, dispatcher, ssrf (added PR-02+) |
| `cmd/` | `ingest`, `dispatcher`, `chaos-sink` binaries (added PR-02+) |
| `docs/adr/` | architecture decision records |

See `docs/IMPLEMENTATION-PLAN.md` for the full PR plan.
