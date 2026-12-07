# hookrelay — Implementation Plan

Source of truth for scope: `Roadmap/02-projects.md` (Flagship A) and `Roadmap/03-skills-program.md` (§7 week plan).
Today = W2 (30 Nov – 6 Dec 2026). Dates below are the roadmap's; they are tight, not padded.

## 0. Ground rules

**You write every line of code/config/Terraform/manifest. Claude reviews like a Staff engineer.**

| Rule | Detail |
|---|---|
| Branches | `<type>/<NN>-<slug>`, e.g. `feat/05-dispatcher-claim`. One PR = one branch = one squashed commit. |
| Commits | Conventional Commits (`feat:`, `fix:`, `test:`, `docs:`, `chore:`, `infra:`). |
| PR size | Target < 400 changed lines excluding generated/test data. If bigger, split. |
| Definition of done (every PR) | Acceptance criteria met · verification commands pasted in PR description · tests written *with* the code · `go test -race ./...` green (Go PRs) · docs listed in the PR updated · no secrets committed. |
| Review loop | Open PR → paste `git diff main...HEAD` (or file list) here → I review → fix → merge → next PR. |
| Learn budget | "Learn first" = 15–30 min of the *official* doc named, then build. Write 200–500 words in `learning-log` after each phase (roadmap learning loop). |
| Toolchain | Go 1.27 (installed), Docker Compose v2, Terraform 1.15, Helm 4. `psql`/`migrate`/`k6` are run through Docker so nothing else to install. |
| Repos | `hookrelay` (app + chart + docs), `platform-infra` (Terraform), `platform-gitops` (Argo CD). Each PR names its repo. |
| Cost guard (FinOps) | Always-on AWS ≤ $35–50/mo. Every infra PR states its monthly cost delta. EKS is `apply` → test → `destroy` only. |

### Reconciliations with the roadmap (decide once, here)

1. **GitOps split.** You listed GitOps under Phase 3, but the roadmap's v0.2 gate says "deployed only through Git". So: **Argo CD bootstrap lives in Phase 2** (PR-19); **CI → ECR → promotion PRs live in Phase 3**.
2. **SSRF & HMAC code land in Phase 1** (roadmap puts them in v0.1). Phase 5 *hardens and proves* them (threat model, admission, NetworkPolicy egress, IMDS audit).
3. **Redis arrives in Phase 3**, not Phase 1. v0.1's dispatcher claims rows straight from Postgres with `FOR UPDATE SKIP LOCKED`. Fewer moving parts while you learn Go + outbox.
4. **DLQ is a state, not a table.** `outbox.status = 'dead'`. Replay = flip state. (Phase 1 reaches `dead`; replay API is Phase 3.)
5. **ADR numbering.** Your PR-01 asks for `001-transactional-outbox.md`; the roadmap numbers outbox as 002. I number ADRs in order written; roadmap IDs in parentheses. Say so if you'd rather keep the roadmap numbers.
6. **IRSA does not exist on kubeadm.** CNPG → S3 needs AWS creds without IRSA. Handled explicitly in PR-20 (ADR-006).
7. **Arm64.** Cost ceiling forces `t4g` Graviton nodes → images must be multi-arch (PR-11).

### ADR index

| ADR | Title | Phase | Roadmap ID |
|---|---|---|---|
| 001 | Transactional outbox in PostgreSQL | 1 | 002 |
| 002 | Lease-based claiming (`SKIP LOCKED`), retry policy, DLQ-as-state | 1 | — |
| 003 | HMAC-SHA256 + timestamp signing, secret rotation overlap | 1 | 006 (part) |
| 004 | SSRF-safe dialer (post-resolution IP check) | 1 | 006 (part) |
| 005 | kubeadm on EC2 + on-demand EKS; arm64; no NAT | 2 | 001 |
| 006 | Pod AWS credentials without IRSA | 2 | — |
| 007 | CloudNativePG + S3 WAL archiving | 2 | 004 |
| 008 | Gateway API over ingress-nginx | 2 | 005 |
| 009 | Redis Streams per-tenant queues; PG remains source of truth | 3 | 003 (part) |
| 010 | Fair scheduling + circuit breaker semantics | 3 | 003 (part) |
| 011 | External uptime probe | 4 | 008 |
| 012 | Trace propagation across the async outbox | 4 | — |
| 013 | SOPS + age before Vault; endpoint-secret encryption at rest | 5 | 007 |
| 014 | HA control plane: cost vs benefit | 6 | — |

### Phase map

| Phase | Roadmap module | Release / date | PRs |
|---|---|---|---|
| 1 | M1 Local Core | v0.1 · 20 Dec 2026 | PR-01 … PR-10 |
| 2 | M2 AWS & K8s IaC (+ Argo bootstrap) | v0.2 · 31 Jan 2027 | PR-11 … PR-21 |
| 3 | M1-rest + M3 Fair queue, breaker, CI/CD | v1.0 · 28 Feb 2027, CI done ~Mar | PR-22 … PR-32 |
| 4 | M4 Observability, OTel, SLOs | v1.1 · 30 Apr 2027 | PR-33 … PR-40 |
| 5 | M5 Supply chain & SSRF security | v1.2 · 31 Jul 2027 | PR-41 … PR-47 |
| 6 | M6 HA, canary, game days | v1.3 · 31 Oct 2027 | PR-48 … PR-56 |

---

# Phase 1 — Local Core (v0.1, by 20 Dec 2026)

**Goal.** A laptop-only system that never loses an accepted event: `POST /api/v1/events` → Postgres (event + outbox rows in one transaction) → dispatcher delivers HMAC-signed, SSRF-safe webhooks with backoff/jitter → dead after max attempts.

**You will learn (only what this phase needs):** Go modules/`go test`, `net/http` + middleware + `context` + graceful shutdown, `pgx`/`pgxpool`, Docker Compose, golang-migrate, transactional outbox, idempotency keys, `FOR UPDATE SKIP LOCKED`, exponential backoff + full jitter, HMAC-SHA256 + constant-time compare, `net.Dialer.Control` for SSRF, `testcontainers-go`, native fuzzing, OpenAPI.
**Not yet:** Redis, Kubernetes, Terraform, Prometheus.

```mermaid
flowchart LR
  subgraph UNTRUSTED["Untrusted: Internet side"]
    P["Producer (curl / k6)"]
    CE["Customer endpoint / chaos-sink"]
  end
  subgraph LAPTOP["Trusted: laptop (docker compose)"]
    subgraph PROC["Go processes"]
      ING["ingest-api :8080<br/>API-key auth, idempotency"]
      DSP["dispatcher<br/>claim loop, retry, HMAC"]
      SSRF["ssrf-safe http.Client"]
    end
    subgraph DB["PostgreSQL 17 (single failure domain)"]
      EV[("events")]
      OB[("outbox")]
      AT[("attempts")]
    end
  end
  P -->|"HTTPS-later, Bearer key + Idempotency-Key"| ING
  ING -->|"1 txn: event + N outbox rows"| EV
  ING --> OB
  DSP -->|"claim: SKIP LOCKED + lease"| OB
  DSP --> SSRF
  SSRF -->|"signed POST, IP checked AFTER DNS"| CE
  DSP -->|"result"| AT
  DSP -->|"pending / delivered / dead"| OB
```
Failure domains: Postgres down ⇒ ingest returns 503 (never 202); dispatcher crash ⇒ lease expires, row re-claimed (at-least-once). Trust boundary: everything a customer controls (URL, response body, DNS) is hostile.

### PR-01 · Skeleton, Postgres Compose, outbox schema, ADR-001
- **Branch / commit:** `feat/01-skeleton-schema` — `feat: repo skeleton, compose postgres, outbox schema migrations`
- **Learn first:** Docker Compose `healthcheck` + `volumes` (docs.docker.com/compose) · golang-migrate "getting started" (SQL files, up/down) · PostgreSQL docs: "Constraints", "Partial Indexes".
- **Files:** `go.mod`, `.gitignore`, `.env.example`, `Makefile`, `docker-compose.yml`, `README.md` (stub), `migrations/000001_init.{up,down}.sql`, `docs/adr/001-transactional-outbox.md`, `docs/IMPLEMENTATION-PLAN.md`.
- **Accept / verify:** see the PR-01 brief given in chat (full criteria + commands).
- **Docs:** ADR-001, README stub (what/why/how to run).

### PR-02 · Config, logging, storage layer, test harness
- **Branch:** `feat/02-storage-harness` — `feat(storage): pgxpool wiring, slog setup, testcontainers harness`
- **Learn first:** `pgxpool` docs (pkg.go.dev/github.com/jackc/pgx/v5/pgxpool) · `log/slog` package overview · testcontainers-go Postgres module.
- **Files:** `internal/config/config.go` (env-only), `internal/storage/{pool.go,migrate.go}`, `internal/testutil/pg.go` (starts container once per package, applies `migrations/`), `cmd/ingest/main.go` (skeleton: config → pool → ping → exit).
- **Accept:** config fails fast with a clear error on missing `DATABASE_URL`; pool honours `ctx` cancellation; tests use real Postgres, no mocks; each test gets an isolated schema or truncated tables.
- **Verify:** `go vet ./... && go test -race ./internal/...` · `make up migrate-up && go run ./cmd/ingest` (prints "db ok").
- **Docs:** README "Run locally" section.

### PR-03 · Ingest: `POST /api/v1/events` with idempotency + outbox in one txn
- **Branch:** `feat/03-ingest-events` — `feat(ingest): idempotent event ingestion with transactional outbox fan-out`
- **Learn first:** Stripe's idempotency design post (read the "Idempotency-Key" API docs) · pgx `BeginFunc`/`Tx` · `INSERT … ON CONFLICT` (postgresql.org/docs → INSERT).
- **Files:** `internal/ingest/{handler.go,service.go,repo.go,auth.go}`, `internal/httpx/{middleware.go,problem.go}` (RFC 9457 errors, request-id, recover), `cmd/ingest/main.go` (graceful shutdown), `hack/seed.sql` (tenant + API key hash + 2 endpoints), tests.
- **Accept:** 202 + `{event_id}` on first call · same key + same body ⇒ same `event_id`, `200`/`202` and **no second outbox row** · same key + different body ⇒ `422` · unknown/revoked key ⇒ `401` · DB down ⇒ `503` · one outbox row per *active* endpoint of the tenant · kill -9 between statements cannot leave an event without its outbox rows (txn test) · 100 concurrent identical requests ⇒ exactly one event.
- **Verify:** `go test -race ./internal/ingest/...` · `make seed && curl -i -H "Authorization: Bearer $KEY" -H "Idempotency-Key: k1" -d '{"type":"t","data":{}}' localhost:8080/api/v1/events` (run twice) · `docker compose exec postgres psql -U hookrelay -c "select count(*) from outbox"`.
- **Docs:** README API example; OpenAPI draft stub (finalised PR-10).

### PR-04 · `internal/signing`: HMAC-SHA256 + timestamp anti-replay
- **Branch:** `feat/04-signing` — `feat(signing): HMAC-SHA256 signatures with timestamp tolerance`
- **Learn first:** Stripe webhook-signature docs (scheme `t=…,v1=…`) · `crypto/hmac` + `hmac.Equal` · Go fuzzing tutorial (go.dev/doc/tutorial/fuzz).
- **Files:** `internal/signing/{sign.go,verify.go,sign_test.go,fuzz_test.go}`. Pure functions, injected clock.
- **Accept:** signs `timestamp + "." + body`; verify accepts either of two secrets (rotation overlap); rejects stale/future timestamps beyond tolerance; constant-time compare; fuzz target never panics.
- **Verify:** `go test -race ./internal/signing/... && go test -fuzz=FuzzVerify -fuzztime=30s ./internal/signing/`
- **Docs:** ADR-003 (header format, tolerance window, overlap rotation, rejected: signing body only, no timestamp).

### PR-05 · Dispatcher: claim loop + single HTTP delivery
- **Branch:** `feat/05-dispatcher-claim` — `feat(dispatcher): lease-claim outbox rows and deliver signed webhooks`
- **Learn first:** PostgreSQL "Explicit Locking → Row-Level Locks" (`SKIP LOCKED`) · `http.Client` timeouts (Cloudflare "The complete guide to Go net/http timeouts") · `context` cancellation.
- **Files:** `internal/outbox/claim.go` (the claim query + lease), `internal/dispatcher/{loop.go,deliver.go}`, `cmd/dispatcher/main.go`, tests.
- **Accept:** N dispatchers never double-claim a row (test with 8 goroutines × 200 rows) · claimed row gets `locked_until`; expired lease is re-claimable · 2xx ⇒ `delivered` + attempt row; non-2xx/timeout ⇒ attempt row with error class, row returns to `pending` (backoff in PR-06) · request carries `X-HookRelay-Signature`, `X-HookRelay-Event-Id`, `X-HookRelay-Attempt`.
- **Safety note:** URLs enter only via `hack/seed.sql` until PR-08, so no untrusted URL reaches this client yet. PR-07 swaps in the SSRF client before any registration API exists.
- **Verify:** `go test -race ./internal/outbox/... ./internal/dispatcher/...` · `make demo` (ingest one event, watch dispatcher log + `select * from attempts`).
- **Docs:** ADR-002 (part 1: claim + lease).

### PR-06 · Retries: exponential backoff + full jitter, max attempts, `dead`
- **Branch:** `feat/06-retry-dead` — `feat(dispatcher): backoff with jitter, max attempts, dead state`
- **Learn first:** AWS Architecture Blog "Exponential Backoff and Jitter" · `math/rand/v2`.
- **Files:** `internal/dispatcher/backoff.go` (+ test), update claim/result code, config for `MAX_ATTEMPTS`, `BACKOFF_BASE`, `BACKOFF_CAP`.
- **Accept:** `next_attempt_at = now + rand(0, min(cap, base·2^n))` (injected RNG + clock, table-driven) · attempt N+1 never before `next_attempt_at` · after `MAX_ATTEMPTS` ⇒ `dead` with `dead_at` · `Retry-After` honoured (capped) on 429/503 · 4xx other than 408/429 still retried? **Decide and record**: default = retry all non-2xx, configurable later.
- **Verify:** `go test -race ./internal/dispatcher/...` · `make demo-fail` (endpoint returns 500, watch row go pending→dead).
- **Docs:** ADR-002 (part 2: retry policy, DLQ-as-state, rejected: separate DLQ table).

### PR-07 · `internal/ssrf`: safe dialer + URL validation
- **Branch:** `feat/07-ssrf-dialer` — `feat(ssrf): block private/link-local/metadata IPs after DNS resolution`
- **Learn first:** Go `net.Dialer.Control` / `ControlContext` doc · OWASP SSRF Prevention Cheat Sheet · "DNS rebinding" (any good explainer, 10 min).
- **Files:** `internal/ssrf/{dialer.go,ranges.go,validate.go,*_test.go}`; dispatcher builds its `http.Client` from it (no redirects to private space; `CheckRedirect` re-validates; cap redirects at 0 or 3).
- **Accept:** blocks loopback, RFC1918, `169.254.0.0/16` (incl. `169.254.169.254`), `100.64/10` CGNAT, `0.0.0.0`, IPv6 `::1`, `fc00::/7`, `fe80::/10`, IPv4-mapped IPv6 (`::ffff:10.0.0.1`), decimal/octal/hex IP literals · check happens in `Control` on the *actual connected* IP (rebinding-proof) · scheme must be `https` (flag `ALLOW_HTTP` + `ALLOW_PRIVATE` for local dev only, default off, logged loudly) · fuzz `ValidateURL` never panics.
- **Verify:** `go test -race ./internal/ssrf/... && go test -fuzz=FuzzValidateURL -fuzztime=30s ./internal/ssrf/` · test with a local listener that resolves a name to 127.0.0.1.
- **Docs:** ADR-004.

### PR-08 · Endpoint registration API + secret rotation
- **Branch:** `feat/08-endpoints-api` — `feat(api): endpoint CRUD with SSRF validation and secret rotation`
- **Learn first:** Zalando or Google AIP resource-design pages (one) · `crypto/rand` · Go `http.ServeMux` method+path patterns.
- **Files:** `internal/endpoints/{handler,service,repo}.go`, route wiring in `cmd/ingest`, tests.
- **Accept:** `POST/GET/PATCH/DELETE /api/v1/endpoints` tenant-scoped (cross-tenant ID ⇒ 404) · URL validated by `ssrf.ValidateURL` at registration **and** re-checked at dial · secret generated server-side, shown once · `POST /endpoints/{id}/rotate-secret` sets `secret_previous` with expiry; signer sends with the current secret, verifier docs show overlap · soft-delete stops new outbox rows but in-flight rows finish.
- **Verify:** `go test -race ./internal/endpoints/...` · curl script `hack/e2e.sh` (shellcheck-clean, `set -euo pipefail`, `trap` cleanup).
- **Docs:** README API section; ADR-003 addendum (rotation).

### PR-09 · `chaos-sink` + graceful shutdown proof
- **Branch:** `feat/09-chaos-sink-shutdown` — `feat(chaos-sink): programmable failing receiver; test: graceful shutdown`
- **Learn first:** `http.Server.Shutdown` · `signal.NotifyContext`.
- **Files:** `cmd/chaos-sink/main.go` (routes: `/ok`, `/500`, `/slow?d=10s`, `/reset`, `/flaky?p=0.3`, signature-verifying `/verify`), `internal/dispatcher` drain logic, `test/integration/shutdown_test.go`.
- **Accept:** SIGTERM to ingest finishes in-flight requests then exits 0 (test sends signal) · SIGTERM to dispatcher stops claiming, finishes in-flight deliveries, releases leases it did not finish · chaos-sink `/verify` proves signatures validate with `internal/signing`.
- **Verify:** `go test -race -tags=integration ./test/integration/...` · `make demo-chaos`.
- **Docs:** README "Failure modes you can reproduce locally".

### PR-10 · OpenAPI, README, v0.1
- **Branch:** `docs/10-openapi-v0.1` — `docs: openapi.yaml, README, tag v0.1`
- **Learn first:** OpenAPI 3.1 basics; RFC 9457 problem details; run `redocly lint` via Docker.
- **Files:** `api/openapi.yaml`, README (architecture, guarantees, non-goals, quickstart), `docs/adr/*` finalised, `CHANGELOG.md`.
- **Accept:** every implemented route is in the spec; spec lints clean; README quickstart works from a fresh clone in < 5 min; `go test -race ./...` green on a clean checkout; tag `v0.1.0` pushed.
- **Verify:** `docker run --rm -v $PWD:/s redocly/cli lint /s/api/openapi.yaml` · `git clone … /tmp/fresh && cd /tmp/fresh && make up migrate-up && make test`.
- **Docs:** this PR *is* the docs PR. Learning-log entry; Article #1 is Linux, not this.

**Phase 1 documentation deliverables**

| Doc | PR |
|---|---|
| ADR-001 outbox | PR-01 |
| ADR-003 signing | PR-04 (+PR-08 addendum) |
| ADR-002 lease/retry/DLQ | PR-05, PR-06 |
| ADR-004 SSRF | PR-07 |
| `api/openapi.yaml` | PR-03 draft → PR-10 final |
| README | PR-01 stub → PR-10 final |

---

# Phase 2 — AWS & Kubernetes IaC (v0.2, by 31 Jan 2027)

**Goal.** Rebuild a staging environment from nothing: AWS account hardened, VPC, a kubeadm cluster on EC2, CNPG with WAL in S3, TLS via Gateway API, hookrelay deployed **only through Git** (Argo CD).

**You will learn:** AWS account hardening + Budgets, Terraform (state, modules, `moved`, drift), VPC/CIDR design by hand, IAM + GitHub OIDC, EC2 + IMDSv2 + SSM, kubeadm + containerd + CNI, Helm chart authoring, CloudNativePG, cert-manager, Gateway API, Route 53, Argo CD app-of-apps, distroless images. (Pairs with CKA W7–W10.)
**Not yet:** Redis, Prometheus, Kyverno, Rollouts.

```mermaid
flowchart TB
  subgraph GH["GitHub (trusted control plane for change)"]
    R1["hookrelay repo"]
    R2["platform-infra"]
    R3["platform-gitops"]
  end
  subgraph AWS["AWS account (ap-south-1)"]
    TFS[("S3 tf state + lock")]
    ECR[("ECR (arm64 images)")]
    S3[("S3 WAL/base backups")]
    R53["Route 53"]
    subgraph VPC["VPC 10.0.0.0/16 — public subnets only, no NAT"]
      SG["Security groups: 443 in, no SSH, SSM only"]
      subgraph K8S["kubeadm cluster: 1 CP + 2 workers (t4g)"]
        ARGO["Argo CD"]
        GWY["Gateway API (Envoy)"]
        CM["cert-manager"]
        subgraph APP["ns: hookrelay"]
          ING["ingest x2"]
          DSP["dispatcher"]
        end
        subgraph DBNS["ns: cnpg"]
          PGC[("Postgres primary + replica")]
        end
      end
    end
  end
  INET["Internet clients"] -->|"TLS 443"| R53 --> GWY --> ING
  ING --> PGC
  DSP --> PGC
  DSP -.->|"egress to customer URLs"| INET
  PGC -->|"WAL archive (instance profile, ADR-006)"| S3
  R3 -->|"pull / sync"| ARGO --> APP
  R2 -->|"OIDC role: plan on PR"| TFS
  R1 -->|"image push (Phase 3)"| ECR
```
Failure domains: single AZ node loss (staging accepts it), CP loss (cluster API gone, workloads keep running), S3 region loss (addressed in Flagship B). Trust boundaries: Internet↔Gateway; Pod↔IMDS (hop-limit + NetworkPolicy, ADR-006); GitHub↔AWS (OIDC, no static keys).

### PR-11 · Dockerfile (multi-arch, distroless, non-root) — repo `hookrelay`
- **Branch:** `feat/11-dockerfile` — `build: multi-stage distroless nonroot images for ingest, dispatcher, chaos-sink`
- **Learn first:** Docker multi-stage + BuildKit cache docs · `docker buildx` multi-platform · distroless README.
- **Files:** `Dockerfile` (one, `ARG CMD`), `.dockerignore`, `Makefile` targets `image`, `image-multiarch`.
- **Accept:** runs as non-root UID, read-only rootfs works, `CGO_ENABLED=0`, `-trimpath`, image < 30 MB, `linux/arm64` + `linux/amd64`.
- **Verify:** `make image && docker run --rm --read-only --user 65532 hookrelay/ingest --help` · `docker image inspect --format '{{.Size}}'` · `docker buildx build --platform linux/arm64,linux/amd64 .`
- **Docs:** README "Build".

### PR-12 · Helm chart v0 — repo `hookrelay`
- **Branch:** `feat/12-helm-chart` — `feat(deploy): helm chart for ingest and dispatcher`
- **Learn first:** Helm "Chart Template Guide" (values, helpers, `_helpers.tpl`) · K8s `securityContext`, probes · when Kustomize is better (one paragraph).
- **Files:** `deploy/helm/hookrelay/{Chart.yaml,values.yaml,templates/*}` — Deployments, Service, ConfigMap, ServiceAccount, migration `Job` (Helm hook), probes (`/healthz`, `/readyz`), resources, `securityContext` already restricted.
- **Accept:** `helm lint` clean · rendered YAML passes `kubeconform -strict` · no secret values in `values.yaml` (refs only) · readiness fails when DB unreachable.
- **Verify:** `helm lint deploy/helm/hookrelay && helm template t deploy/helm/hookrelay | docker run -i --rm ghcr.io/yannh/kubeconform -strict -summary`
- **Docs:** chart README (values table).

### PR-13 · `platform-infra` bootstrap: account hardening, Budgets, remote state — repo `platform-infra`
- **Branch:** `infra/13-bootstrap-state` — `infra: remote state bucket, budgets, account hardening notes`
- **Learn first:** Terraform S3 backend docs (check current locking: `use_lockfile` vs DynamoDB — newer Terraform deprecates DynamoDB locking; pick what the docs recommend *now* and record it) · AWS Budgets · IAM Identity Center or a non-root admin + MFA.
- **Files:** `bootstrap/` (state bucket versioned+SSE+public-access-block, optional lock table), `envs/staging/backend.tf`, `modules/budgets`, `docs/account-hardening.md` (root MFA, no access keys on root, CloudTrail, billing alerts), `.tflint.hcl`, `Makefile`.
- **Accept:** `terraform plan` clean on second run · budget alarm at 50/80/100% **tested** by lowering the threshold once · bucket denies non-TLS.
- **Verify:** `terraform fmt -check -recursive && terraform validate && tflint --recursive && terraform plan -detailed-exitcode` (exit 0 on 2nd run).
- **Docs:** README of the repo; cost table.

### PR-14 · `vpc` module + CIDR plan — repo `platform-infra`
- **Branch:** `infra/14-vpc-module` — `infra(vpc): module with 3-AZ public subnets, no NAT`
- **Learn first:** VPC docs: subnets, route tables, IGW, gateway endpoints (S3 is free) · CIDR math by hand (roadmap W7 deliverable).
- **Files:** `modules/vpc/{main,variables,outputs}.tf`, `docs/cidr-plan.md` (hand-derived, then confirmed with `terraform console cidrsubnet`), `envs/staging/main.tf`.
- **Accept:** CIDR plan written *before* code · S3 gateway endpoint · flow logs optional/off (cost) · no NAT gateway (≈$32/mo saved, ADR-005) · outputs consumed by later modules.
- **Verify:** `terraform validate && terraform plan` · `terraform console <<< 'cidrsubnet("10.0.0.0/16",8,1)'` matches your hand answer.
- **Docs:** ADR-005 (kubeadm on EC2 vs EKS, public subnets/no NAT, arm64, cost math).

### PR-15 · `iam-oidc` module: GitHub → AWS, ECR — repo `platform-infra`
- **Branch:** `infra/15-github-oidc` — `infra(iam): github oidc provider, scoped roles, ECR repo`
- **Learn first:** GitHub docs "Configuring OpenID Connect in AWS" · IAM trust-policy `sub` conditions.
- **Files:** `modules/iam-oidc`, roles: `tf-plan` (read-only, any PR), `tf-apply` (main + environment), `ecr-push` (hookrelay repo, main only), ECR repo with lifecycle + scan-on-push.
- **Accept:** trust policy pins `repo:ravin00/<repo>:ref:refs/heads/main` / `pull_request` per role (no wildcard `*`) · zero static keys · `ecr-push` cannot touch anything but one repo.
- **Verify:** `terraform validate && terraform plan` · after apply: a throwaway workflow `aws sts get-caller-identity` succeeds on main, fails from a fork/other branch.
- **Docs:** `docs/iam.md` (who can assume what).

### PR-16 · `ec2-k8s-cluster` module + kubeadm bootstrap — repo `platform-infra`
- **Branch:** `infra/16-ec2-kubeadm` — `infra(k8s): ec2 kubeadm cluster 1 cp + 2 workers, imdsv2, ssm`
- **Learn first:** kubeadm "Creating a cluster" · containerd systemd cgroup driver · IMDSv2 (`http_tokens=required`) · SSM Session Manager.
- **Files:** `modules/ec2-k8s-cluster/*`, `scripts/bootstrap-cp.sh`, `scripts/bootstrap-worker.sh` (idempotent, `set -euo pipefail`, `shellcheck`-clean), SG rules, instance profile, `docs/runbooks/cluster-rebuild.md`.
- **Accept:** `http_tokens = required`, hop limit decision recorded (ADR-006) · no inbound 22 · nodes reach `Ready` · `kubectl` via SSM port-forward · **monthly cost estimate** in PR (t4g.medium CP + 2×t4g.small is ~at the ceiling — stop-script `hack/aws-pause.sh` for idle weeks) · CNI chosen (Calico or Cilium) and recorded.
- **Verify:** `terraform validate && tflint && terraform apply` · `kubectl get nodes -o wide` · `kubectl -n kube-system get pods` · `aws ec2 describe-instances --query '...MetadataOptions'` shows `required`.
- **Docs:** runbook; CKA lab notes into `learning-log`.

### PR-17 · Policy as code + plan-on-PR — repo `platform-infra`
- **Branch:** `infra/17-conftest-plan-ci` — `ci(infra): tflint, conftest policies, terraform plan on PR`
- **Learn first:** Conftest/OPA Rego basics (policy "deny[msg]") · GitHub Actions + OIDC `aws-actions/configure-aws-credentials`.
- **Files:** `policy/{sg.rego,iam.rego,s3.rego}`, `.github/workflows/plan.yml`, `policy/*_test.rego`.
- **Accept:** policy blocks `0.0.0.0/0` on non-443, `iam:*`/`"Resource":"*"` with wildcard actions, S3 without public-access-block/encryption, IMDS `optional` · PR comment with plan · negative test: a deliberately insecure SG fails CI.
- **Verify:** `terraform show -json plan.out > plan.json && conftest test plan.json -p policy/` · `opa test policy/`.
- **Docs:** `docs/policy.md`.

### PR-18 · `s3-backups` + `dns` modules — repo `platform-infra`
- **Branch:** `infra/18-s3-dns` — `infra: s3 backups bucket (versioned, encrypted) and route53 zone`
- **Learn first:** S3 versioning/lifecycle/SSE · bucket policy `aws:SecureTransport` · Route 53 records.
- **Files:** `modules/s3-backups`, `modules/dns`, bucket-policy scoped to the WAL principal.
- **Accept:** versioning + SSE + public-access-block + TLS-only + lifecycle (WAL 14d, base backups 30d) · prefix-scoped policy · DR replication (`ap-southeast-1`) deliberately **deferred to Flagship B W36**, noted in README.
- **Verify:** `terraform validate && conftest test` · `aws s3api get-bucket-versioning --bucket …`.
- **Docs:** cost table update.

### PR-19 · `platform-gitops` bootstrap: Argo CD, app-of-apps, cert-manager, Gateway API — repo `platform-gitops`
- **Branch:** `feat/19-argocd-bootstrap` — `feat: argo cd bootstrap, app-of-apps, cert-manager, gateway controller`
- **Learn first:** Argo CD "Cluster Bootstrapping" + app-of-apps · Gateway API concepts (GatewayClass/Gateway/HTTPRoute) · cert-manager ACME DNS-01 or HTTP-01.
- **Files:** `bootstrap/`, `apps/{cert-manager,cnpg,gateway,hookrelay}.yaml`, `envs/staging/`, `docs/adr/008-gateway-api.md`.
- **Accept:** one `kubectl apply -f bootstrap/` brings up everything · a deliberate manual drift (`kubectl scale`) is reverted by self-heal · valid Let's Encrypt cert on the staging hostname · `kubeconform` clean.
- **Verify:** `kubectl -n argocd get applications` all `Synced/Healthy` · `curl -vI https://staging.<domain>` · `kubeconform -strict -summary -ignore-missing-schemas`.
- **Docs:** ADR-008; `docs/gitops-flow.md`.

### PR-20 · CloudNativePG + S3 WAL archiving — repos `platform-gitops` (+ `platform-infra` for IAM)
- **Branch:** `feat/20-cnpg-wal-s3` — `feat(db): cloudnativepg cluster with barman WAL archive to S3`
- **Learn first:** CNPG docs: Backup, Recovery, "Cloud-native object store" (Barman Cloud) · `pg_stat_archiver`.
- **Files:** `apps/cnpg-cluster/cluster.yaml`, `ScheduledBackup`, IAM policy on worker instance profile scoped to the bucket prefix, `NetworkPolicy` denying pod → `169.254.169.254` everywhere **except** the cnpg namespace, `docs/adr/006-pod-aws-creds.md`, `docs/adr/007-cnpg-s3.md`.
- **Accept:** WAL files appear in S3 · `pg_stat_archiver.failed_count = 0` · **PITR proven once**: restore to a timestamp into a scratch cluster and read data back · killing the primary pod promotes the replica (note time) · ADR-006 states the weakness (node-level creds) and the Phase 5 exit (self-hosted OIDC/IRSA or Pod-Identity-style agent).
- **Verify:** `kubectl cnpg status hookrelay-db` · `aws s3 ls s3://…/wal/ --recursive | tail` · `kubectl exec … -- psql -c "select * from pg_stat_archiver"`.
- **Docs:** ADR-006, ADR-007, `docs/runbooks/pitr-restore.md`.

### PR-21 · hookrelay on staging via GitOps; tag v0.2 — repos `hookrelay`, `platform-gitops`
- **Branch:** `feat/21-staging-deploy` — `feat: deploy hookrelay to staging via argo cd; tag v0.2.0`
- **Learn first:** Argo CD sync waves/hooks · Helm values layering per env.
- **Files:** `platform-gitops/apps/hookrelay`, `envs/staging/values.yaml`, `hack/smoke.sh`, ExternalSecret-less secrets for now (SOPS arrives Phase 5; interim = sealed manual `kubectl create secret`, **documented as debt**).
- **Accept:** `smoke.sh` posts an event over HTTPS and sees it delivered to a chaos-sink pod · `terraform destroy && apply` + bootstrap = working staging; **record the rebuild time** · zero manual `kubectl apply` of app resources.
- **Verify:** `./hack/smoke.sh https://staging.<domain>` · `kubectl -n argocd get app hookrelay -o jsonpath='{.status.sync.status}'` · time the rebuild.
- **Docs:** README "Staging", ADR-005 cost actuals, Article #2 draft ("Self-managed K8s on AWS vs EKS: cost, control, Terraform trade-offs").

**Phase 2 documentation deliverables**

| Doc | PR |
|---|---|
| ADR-005 kubeadm vs EKS / no NAT / arm64 | PR-14 |
| ADR-006 pod AWS creds | PR-16 draft, PR-20 final |
| ADR-007 CNPG + S3 | PR-20 |
| ADR-008 Gateway API | PR-19 |
| `account-hardening.md`, `cidr-plan.md`, `iam.md`, `policy.md` | PR-13/14/15/17 |
| Runbooks: cluster-rebuild, pitr-restore | PR-16, PR-20 |
| Article #2 | PR-21 |

---

# Phase 3 — Fair Queueing, Circuit Breakers, CI/CD & GitOps promotion (v1.0 by 28 Feb 2027)

**Goal.** Prove the headline claim: a tenant whose endpoint hangs for 10 s adds < 50 ms p99 to healthy tenants. Then automate build → scan → push (OIDC) → promotion PR.

**You will learn:** Redis Streams (consumer groups, `XADD/XREADGROUP/XACK/XAUTOCLAIM`), `go-redis`, outbox relay patterns, fair scheduling (round-robin/DRR), bulkheads, circuit-breaker state machine, DLQ replay safety, k6 scenarios + thresholds, `pprof`, GitHub Actions, Trivy, `govulncheck`, ECR, promotion-by-PR. (Pairs with CKA exam W13 → SAA W14+.)

```mermaid
flowchart LR
  subgraph UNTRUSTED["Untrusted"]
    P["Producers"]
    CE1["Healthy endpoints"]
    CE2["Noisy endpoint (10s hang)"]
  end
  subgraph CLUSTER["kubeadm cluster"]
    ING["ingest x2"]
    subgraph PGD["Failure domain: Postgres (source of truth)"]
      PG[("events / outbox / attempts")]
    end
    REL["outbox relay<br/>(poll → XADD)"]
    subgraph RDS["Failure domain: Redis (derived state, rebuildable)"]
      S1[["stream t:A"]]
      S2[["stream t:B"]]
      S3[["stream t:noisy"]]
    end
    subgraph D["dispatcher"]
      SCH["fair scheduler<br/>per-tenant semaphore"]
      BR["circuit breaker per endpoint"]
      SSRF["ssrf client"]
    end
  end
  P --> ING --> PG
  PG --> REL --> S1 & S2 & S3
  S1 & S2 & S3 --> SCH --> BR --> SSRF
  SSRF --> CE1
  SSRF -.->|"timeouts → breaker opens"| CE2
  D -->|"attempts, dead"| PG
  subgraph CI["GitHub Actions → ECR → PR to platform-gitops"]
    GHA["lint, test -race, govulncheck, Trivy"]
  end
  GHA -.->|"OIDC push, bump image tag PR"| CLUSTER
```
Rule: **Redis may be lost entirely; the relay re-enqueues from Postgres.** Duplicates are possible ⇒ receivers dedupe on `X-HookRelay-Event-Id`.

### PR-22 · Redis + `internal/queue` (Streams wrapper) — repo `hookrelay`
- **Branch:** `feat/22-redis-queue` — `feat(queue): redis streams wrapper with consumer groups`
- **Learn first:** redis.io "Redis Streams" tutorial (consumer groups, PEL, `XAUTOCLAIM`) · go-redis v9 basics.
- **Files:** `docker-compose.yml` (+redis), `internal/queue/{queue.go,redis.go}` behind a **consumer-defined interface**, testcontainers Redis, tests.
- **Accept:** enqueue/dequeue/ack · un-acked message reclaimed after idle timeout via `XAUTOCLAIM` · `MAXLEN ~` bound · Redis down ⇒ typed error (no panic).
- **Verify:** `go test -race ./internal/queue/...`
- **Docs:** ADR-009 draft.

### PR-23 · Outbox relay (PG → Redis), crash-safe
- **Branch:** `feat/23-outbox-relay` — `feat(relay): move due outbox rows into per-tenant streams`
- **Learn first:** "Transactional Outbox / Polling Publisher" (microservices.io) · `LISTEN/NOTIFY` as a *wake-up hint only* (optional).
- **Files:** `internal/relay/*`, `cmd/relay` (or a goroutine in dispatcher — **decide in ADR-009**), outbox column `enqueued_at` migration `000002`.
- **Accept:** crash after `XADD` before PG update ⇒ duplicate enqueue, never a loss (test injects fault) · dispatcher dedupes on outbox id within a window · wiping Redis then restarting relay re-delivers all `pending` · relay lag metric hook point exists.
- **Verify:** `go test -race ./internal/relay/...` · `make demo-redis-wipe`.
- **Docs:** ADR-009 final (rejected: Redis-only queue, Kafka, Postgres-only at scale — with the numbers where Postgres-only breaks).

### PR-24 · Per-tenant fair scheduler + bounded concurrency
- **Branch:** `feat/24-fair-scheduler` — `feat(dispatcher): per-tenant fair scheduling with bounded concurrency`
- **Learn first:** Cox-Buday *Concurrency in Go* — worker pools/bulkheads chapter · Deficit Round Robin (one explainer) · `golang.org/x/sync/semaphore`.
- **Files:** `internal/dispatcher/{scheduler.go,pool.go}`, config (`GLOBAL_WORKERS`, `TENANT_MAX_CONCURRENCY`).
- **Accept:** test: 1 tenant with 10 000 queued items cannot hold more than `TENANT_MAX_CONCURRENCY` workers; 9 others still get ≥ their fair share (assert counts, injected fake clock) · no goroutine leaks (`goleak`) · cancel drains cleanly.
- **Verify:** `go test -race -count=20 ./internal/dispatcher/...` (run 20× for flakiness).
- **Docs:** ADR-010 (rejected: global FIFO, worker-per-tenant).

### PR-25 · `internal/breaker`: circuit-breaker state machine (pure)
- **Branch:** `feat/25-breaker` — `feat(breaker): closed/open/half-open with injected clock`
- **Learn first:** Fowler "CircuitBreaker" · Nygard *Release It!* summary (stability patterns).
- **Files:** `internal/breaker/{breaker.go,breaker_test.go}`.
- **Accept:** opens after N consecutive failures/timeouts · open ⇒ reject instantly · after cooldown exactly **one** half-open probe · probe success closes, failure re-opens with longer cooldown (capped) · concurrency-safe · table tests + `-race` hammer test.
- **Verify:** `go test -race -count=50 ./internal/breaker/...`
- **Docs:** state diagram in package doc comment.

### PR-26 · Breaker in dispatcher + DLQ semantics
- **Branch:** `feat/26-breaker-dispatch` — `feat(dispatcher): per-endpoint breaker integration`
- **Learn first:** re-read your ADR-002 retry policy.
- **Files:** dispatcher wiring, registry `map[endpointID]*Breaker` with eviction, ADR-010 section.
- **Accept:** breaker-open ⇒ item rescheduled with `next_attempt_at = reopen time` and **does not consume an attempt** (record rationale) · healthy tenant latency unaffected in an integration test with a hanging endpoint · state transitions logged with endpoint_id.
- **Verify:** `go test -race -tags=integration ./test/integration/...` (`TestNoisyNeighbor`).
- **Docs:** ADR-010 final.

### PR-27 · DLQ list/replay + delivery inspection API
- **Branch:** `feat/27-dlq-replay-audit` — `feat(api): dlq replay and delivery audit endpoints`
- **Learn first:** Google AIP-158 cursor pagination · idempotent replay design.
- **Files:** `internal/dlq/*`, `internal/audit/*`, handlers: `GET /api/v1/deliveries`, `GET /api/v1/deliveries/{id}/attempts`, `POST /api/v1/dlq/replay` (single ids or filter+limit), migration `000003` if you add `replayed_from`.
- **Accept:** tenant-scoped · replay flips `dead → pending` once (double-replay is a no-op) · batch capped + per-tenant rate-limited · replayed deliveries carry a header/flag · cursor pagination stable under inserts.
- **Verify:** `go test -race ./internal/dlq/... ./internal/audit/...` · `hack/e2e.sh` extended.
- **Docs:** `openapi.yaml` updated, README.

### PR-28 · `chaos-sink` scenarios for the benchmark
- **Branch:** `feat/28-chaos-scenarios` — `feat(chaos-sink): scenario profiles (slow-loris, 500 storm, reset)`
- **Learn first:** `net/http` hijack for TCP resets · how slow-loris differs from slow response.
- **Files:** `cmd/chaos-sink` profiles, `test/k6/` skeleton.
- **Accept:** profiles selectable per path/header: constant 10 s hang, random 500s, connection reset, slow-body trickle.
- **Verify:** `go test -race ./cmd/chaos-sink/...` · `curl` each profile.
- **Docs:** `docs/chaos-sink.md`.

### PR-29 · k6 noisy-neighbor benchmark + pprof finding → **v1.0**
- **Branch:** `feat/29-k6-noisy-neighbor` — `test(load): k6 noisy-neighbor benchmark; tag v1.0.0`
- **Learn first:** k6 scenarios + thresholds · Little's law (3 paragraphs) · `go tool pprof` basics.
- **Files:** `test/k6/noisy.js` (10 healthy tenants + 2 noisy), `docs/benchmarks/v1.0.md`, one *before/after* pprof fix.
- **Accept:** recorded table: max sustained events/s, delivery p95/p99, **noisy-neighbor delta (target < 50 ms p99)**, with hardware stated · thresholds fail the run when SLO missed · at least one profiled bottleneck fixed with before/after numbers.
- **Verify:** `docker run --rm -i --network host grafana/k6 run - < test/k6/noisy.js` · `go tool pprof -http=:0 cpu.out`.
- **Docs:** README benchmark table (**only measured numbers**), Article #3 draft, tag `v1.0.0`.

### PR-30 · Minimal public status page
- **Branch:** `feat/30-status-page` — `feat: public status page backed by a synthetic delivery canary`
- **Learn first:** statuspage design basics; HTTPRoute for a second hostname.
- **Files:** `cmd/canary` (sends an event to chaos-sink every minute, records success/latency to PG), `GET /status.json`, static HTML, gitops route.
- **Accept:** page shows last-hour success rate + p95 · canary uses a real tenant, not a bypass.
- **Verify:** `curl https://status.<domain>/status.json | jq`.
- **Docs:** README link; replaced by Prometheus-fed version in Phase 4.

### PR-31 · GitHub Actions CI — repo `hookrelay`
- **Branch:** `ci/31-actions-ci` — `ci: lint, test -race, govulncheck, trivy, helm lint`
- **Learn first:** Actions caching + `permissions:` least privilege · `golangci-lint` config · Trivy action.
- **Files:** `.github/workflows/ci.yml`, `.golangci.yml`, coverage gate on domain packages (`internal/{ingest,dispatcher,breaker,signing,ssrf}` ≥ meaningful threshold you choose, justified).
- **Accept:** `permissions: contents: read` by default · required status checks on `main` · `-race` + integration tests run (service containers) · pinned action SHAs.
- **Verify:** push a branch, all checks green; push a branch with a data race ⇒ red.
- **Docs:** `docs/ci.md`; CI badge.

### PR-32 · ECR push via OIDC + promotion PRs — repos `hookrelay`, `platform-gitops`
- **Branch:** `ci/32-ecr-promotion` — `ci: build multi-arch, push to ecr via oidc, open promotion pr`
- **Learn first:** Argo CD + image tag pinning (digest) · `gh pr create` in Actions with a scoped token/App.
- **Files:** `.github/workflows/release.yml`, gitops `envs/{staging,prod}/`, promotion workflow (staging auto-PR on merge; prod PR requires approval).
- **Accept:** image referenced by **digest** · no static AWS keys (grep proves it) · merge to main ⇒ staging PR opens; merge it ⇒ Argo syncs · prod only via second PR · **deploy lead time measured** (merge → running) and logged.
- **Verify:** `gh run list` · `kubectl -n hookrelay get deploy -o jsonpath='{..image}'` shows the digest · `grep -r AWS_SECRET_ACCESS_KEY .github` returns nothing.
- **Docs:** `docs/delivery.md` + pipeline diagram; Article #3 final.

**Phase 3 documentation deliverables**

| Doc | PR |
|---|---|
| ADR-009 Redis Streams / outbox relay | PR-22 draft, PR-23 |
| ADR-010 fair scheduling + breaker | PR-24, PR-26 |
| `openapi.yaml` (DLQ, deliveries) | PR-27 |
| `docs/benchmarks/v1.0.md`, README table | PR-29 |
| `docs/ci.md`, `docs/delivery.md` | PR-31, PR-32 |
| Article #3 | PR-29 → PR-32 |

---

# Phase 4 — Observability, OpenTelemetry & SLOs (v1.1 by 30 Apr 2027)

**Goal.** Every alert is symptom-based, SLO-driven, links to a runbook, and one trace follows an event from ingest through the async queue to delivery.

**You will learn:** Prometheus data model + PromQL (`rate`, `histogram_quantile`, recording rules, cardinality), Alertmanager routing, Grafana dashboards-as-code, Loki labels vs content, OTel SDK + Collector, trace propagation across async boundaries (links, W3C `traceparent`), Tempo, SLI/SLO/error budgets, multi-window multi-burn-rate alerts, `promtool` unit tests, Route 53 health checks.

```mermaid
flowchart LR
  subgraph APPNS["hookrelay pods"]
    ING["ingest"]; REL["relay"]; DSP["dispatcher"]
  end
  ING -->|"/metrics"| PROM["Prometheus"]
  REL -->|"/metrics"| PROM
  DSP -->|"/metrics"| PROM
  APPNS -->|"OTLP traces"| OC["OTel Collector"] --> TEMPO[("Tempo")]
  APPNS -->|"JSON stdout"| ALLOY["log collector"] --> LOKI[("Loki")]
  PROM --> AM["Alertmanager"] -->|"page/notify"| ONCALL["You (Slack/email)"]
  PROM --> GRAF["Grafana"]
  LOKI --> GRAF
  TEMPO --> GRAF
  PG[("Postgres: outbox<br/>carries traceparent")] -.-> REL
  subgraph OUTSIDE["OUTSIDE the cluster (own failure domain)"]
    R53HC["Route 53 health check"] --> CW["CloudWatch alarm → SNS → email"]
  end
  R53HC -->|"HTTPS probe"| ING
```
Failure-domain point: if the whole cluster dies, only the outside probe can tell you (ADR-011). Cardinality rule: label by `tenant_tier`/`outcome`, **never** raw `tenant_id`/`endpoint_id` on high-volume metrics (put those in logs/traces).

### PR-33 · `internal/metrics`: RED + queue + breaker — repo `hookrelay`
- **Branch:** `feat/33-metrics` — `feat(metrics): prometheus RED, queue lag, breaker state`
- **Learn first:** Prometheus docs "Metric types", "Histograms and summaries", client_golang `promauto` · RED method.
- **Files:** `internal/metrics/*`, `/metrics` on a separate admin port, instrumentation in ingest/relay/dispatcher.
- **Accept:** `ingest_requests_total{code}`, `ingest_duration_seconds` (buckets justified around 2 s SLO), `delivery_attempts_total{outcome}`, `delivery_latency_seconds` (ingest→first-attempt-complete), `outbox_oldest_pending_age_seconds`, `queue_depth`, `breaker_state` · bounded label cardinality (test asserts label set) · metrics port not exposed via Gateway.
- **Verify:** `go test -race ./internal/metrics/...` · `curl localhost:9090/metrics | grep -c hookrelay_` · `promtool check metrics < <(curl -s localhost:9090/metrics)`.
- **Docs:** `docs/metrics.md` (name, type, labels, meaning).

### PR-34 · Structured logging conventions + redaction
- **Branch:** `feat/34-logging` — `feat(log): slog JSON, correlation ids, secret/payload redaction`
- **Learn first:** `slog.Handler`/`ReplaceAttr` · Loki "label best practices".
- **Files:** `internal/logx/*`, middleware adds `request_id`, workers add `event_id`, `delivery_id`, `tenant_id` (as fields, not labels).
- **Accept:** a test proves signatures, secrets, API keys, and payload bodies never appear in logs · errors carry wrapped context · log level via env.
- **Verify:** `go test -race ./internal/logx/...` · run demo, `jq -c 'select(.level=="ERROR")'`.
- **Docs:** `docs/logging.md`.

### PR-35 · kube-prometheus-stack + dashboards-as-code — repo `platform-gitops`
- **Branch:** `feat/35-prom-stack` — `feat(obs): kube-prometheus-stack, servicemonitors, grafana dashboards`
- **Learn first:** prometheus-operator CRDs (`ServiceMonitor`, `PrometheusRule`) · Grafana provisioning.
- **Files:** `apps/observability/`, Helm chart `ServiceMonitor`, dashboards JSON (RED, queue/breaker, noisy-neighbor) in Git.
- **Accept:** retention + storage sized for the budget (record GB and $) · resource requests/limits set · dashboards survive pod restart (provisioned, not clicked) · Prometheus doesn't OOM the small nodes (check `kubectl top`).
- **Verify:** `kubectl -n monitoring get pods` · port-forward Grafana; PromQL `histogram_quantile(0.99, sum by (le)(rate(hookrelay_delivery_latency_seconds_bucket[5m])))` returns data.
- **Docs:** `docs/dashboards.md`; cost delta.

### PR-36 · Loki + log collection — repo `platform-gitops`
- **Branch:** `feat/36-loki` — `feat(obs): loki single-binary + collector, logql examples`
- **Learn first:** Loki architecture (single binary, chunks, labels) · LogQL basics.
- **Files:** `apps/loki/`, collector config (labels: `namespace`, `app`, `level` only), S3 or PV storage decision.
- **Accept:** find all logs for one `event_id` in < 10 s via LogQL · retention bounded · no high-cardinality labels.
- **Verify:** `logcli query '{app="dispatcher"} | json | event_id="<id>"'`.
- **Docs:** `docs/logql-cheatsheet.md`.

### PR-37 · OTel tracing across the async boundary
- **Branch:** `feat/37-otel-traces` — `feat(trace): otel spans across ingest → outbox → relay → dispatch`
- **Learn first:** OTel Go getting-started · W3C Trace Context · OTel "span links" for async/messaging semantic conventions.
- **Files:** `internal/telemetry/*`, migration `000004` (`outbox.traceparent`), stream message field, Collector + Tempo manifests.
- **Accept:** one trace (or linked traces) shows ingest span → relay span → delivery span with attempt number · sampling decision documented (head 100% in staging, note cost at scale) · tracing off ⇒ zero behavior change · test with in-memory span exporter.
- **Verify:** `go test -race ./internal/telemetry/...` · Grafana Explore → Tempo → search by `event_id`.
- **Docs:** ADR-012 (rejected: trace only inside one process; propagate via headers only), `docs/tracing.md`.

### PR-38 · SLIs, SLOs, burn-rate alerts + `promtool` tests
- **Branch:** `feat/38-slo-alerts` — `feat(slo): slo.md, recording rules, multi-window burn-rate alerts`
- **Learn first:** SRE Workbook ch. 5 "Alerting on SLOs" · Hidalgo ch. on SLIs.
- **Files:** `docs/slo.md` (SLIs: ingestion availability 99.9%/28d, first-attempt delivery <2 s for 99%), error-budget policy, `observability/rules/*.yaml`, `observability/tests/*_test.yaml`.
- **Accept:** fast (14.4×/1h+5m) and slow (6×/6h+30m) burn alerts, symptom-based only · each alert has `runbook_url` · promtool tests simulate an outage and a slow burn, run in CI · noisy tenants excluded from the global delivery SLI by documented rule (so one bad customer doesn't burn your budget).
- **Verify:** `promtool check rules observability/rules/*.yaml && promtool test rules observability/tests/*.yaml` · `amtool check-config`.
- **Docs:** `slo.md`, budget policy.

### PR-39 · Runbooks + external probe + status page rewiring
- **Branch:** `feat/39-runbooks-probe` — `feat(ops): runbooks, route53 external probe, status from prometheus`
- **Learn first:** Route 53 health checks + CloudWatch alarms + SNS · runbook structure (symptom → impact → dashboards → mitigations → escalation).
- **Files:** `docs/runbooks/{ingest-5xx,delivery-slo-burn,queue-lag,breaker-storm,pg-failover}.md`, `platform-infra/modules/uptime-probe`, `scripts/check-runbook-links.sh`.
- **Accept:** CI fails if an alert lacks a working runbook link · probe pages you when the **whole cluster is stopped** (prove it by stopping the instances once) · ADR-011 records why Route 53 over in-cluster blackbox.
- **Verify:** `./scripts/check-runbook-links.sh` · stop cluster → email arrives; record time-to-detect.
- **Docs:** ADR-011, runbooks.

### PR-40 · SLO report, capacity doc, profiling write-up → **v1.1**
- **Branch:** `docs/40-slo-capacity-v1.1` — `docs: monthly slo report, capacity model; tag v1.1.0`
- **Learn first:** USE method (Gregg); Little's law applied to workers.
- **Files:** `docs/slo-reports/2027-04.md` (script-generated from PromQL), `docs/capacity.md` (saturation points from k6), flame graph under load (L11).
- **Accept:** every alert → runbook · one trace across async queue shown in docs · report computed, not hand-typed.
- **Verify:** `make slo-report MONTH=2027-04` · `promtool test rules` in CI.
- **Docs:** Article #5 ("Observability & SLOs for async distributed systems").

**Phase 4 documentation deliverables**

| Doc | PR |
|---|---|
| `metrics.md`, `logging.md`, `tracing.md`, `dashboards.md` | PR-33/34/37/35 |
| ADR-011 external probe, ADR-012 trace propagation | PR-39, PR-37 |
| **`slo.md`** + budget policy | PR-38 |
| Runbooks (≥ 5) | PR-39 |
| SLO monthly report, `capacity.md` | PR-40 |

---

# Phase 5 — Supply Chain & SSRF Security (v1.2 by 31 Jul 2027)

**Goal.** An unsigned or vulnerable image cannot run; SSRF to `169.254.169.254` is blocked at three layers (app dialer, NetworkPolicy, IMDSv2); every claim is demonstrated, not asserted.

**You will learn:** STRIDE, Semgrep, `govulncheck`, Trivy, Syft SBOM (SPDX/CycloneDX), Cosign keyless (Fulcio/Rekor, GitHub OIDC identity), Kyverno `verifyImages` + validate policies, Pod Security Standards `restricted`, NetworkPolicy egress with CIDR `except`, SOPS + age, envelope encryption (AES-GCM), IRSA-equivalent on kubeadm. (Pairs with CKS prep.)

```mermaid
flowchart TB
  subgraph BUILD["Build trust zone (GitHub Actions, OIDC identity)"]
    SRC["source"] --> SCAN["Semgrep + govulncheck + Trivy(HIGH=fail)"]
    SCAN --> IMG["image by digest"]
    IMG --> SBOM["Syft SBOM"]
    IMG --> SIG["Cosign keyless sign + attest"]
  end
  SIG --> ECR[("ECR")]
  subgraph CLUSTER["Cluster trust zone"]
    ADM["Kyverno admission: verifyImages + PSS restricted"]
    subgraph NS["ns hookrelay: default-deny NetworkPolicy"]
      DSP["dispatcher<br/>ssrf dialer + SecCtx restricted"]
      ING["ingest"]
    end
    PGC[("Postgres: endpoint secrets AES-GCM encrypted")]
    SOPS["SOPS+age secrets in Git"]
  end
  ECR -->|"pull"| ADM -->|"only signed+allowed"| NS
  SOPS -->|"decrypt at sync"| NS
  DSP -->|"egress allowed: public internet"| CUST["Customer endpoints"]
  DSP -. "BLOCKED: 169.254.169.254, RFC1918" .-> IMDS["EC2 IMDS (IMDSv2, hop-limit)"]
  ATT["Attacker-controlled DNS / redirect"] -. "rebinding attempt" .-> DSP
```
Defence in depth for SSRF: (1) app dialer checks the connected IP, (2) NetworkPolicy denies metadata/private egress, (3) IMDSv2 + hop-limit so a pod cannot obtain a token anyway.

### PR-41 · STRIDE threat model — repo `hookrelay`
- **Branch:** `docs/41-threat-model` — `docs: STRIDE threat model with data-flow diagram`
- **Learn first:** Microsoft STRIDE intro; OWASP Threat Modeling cheat sheet; one real webhook-security postmortem (e.g., a public SSRF write-up).
- **Files:** `docs/threat-model.md` (assets, trust boundaries, DFD, STRIDE table per boundary, mitigations mapped to PRs, residual risk), GitHub issues for each gap.
- **Accept:** every mitigation is either implemented (link to code/test) or has a tracked issue · includes: SSRF, replay, secret leakage in logs, tenant isolation (IDOR), poisoned payload sizes (body limit), noisy-neighbor DoS, supply chain.
- **Verify:** peer-style review with me; `grep -c "| Mitigation" docs/threat-model.md`.
- **Docs:** `threat-model.md`.

### PR-42 · CI security gates
- **Branch:** `ci/42-security-gates` — `ci: semgrep, blocking govulncheck, trivy fail on HIGH`
- **Learn first:** Semgrep Go rules (`p/golang`, `p/gosec`) · Trivy severity + `--ignore-unfixed` trade-off · `govulncheck` reachability.
- **Files:** `.github/workflows/security.yml`, `.trivyignore` (each entry with expiry + reason), Semgrep config.
- **Accept:** a seeded vulnerable dependency or `exec.Command(userInput)` fails CI (failing-build demo screenshot/log committed) · ignore list is reviewed, dated.
- **Verify:** push the seeded-bad branch ⇒ red; revert ⇒ green. `govulncheck ./...` local.
- **Docs:** `docs/ci.md` security section.

### PR-43 · SBOM + Cosign keyless signing + attestations
- **Branch:** `ci/43-sbom-cosign` — `ci: syft sbom, cosign keyless sign and attest`
- **Learn first:** Sigstore docs: keyless, Fulcio identity, Rekor transparency log · `cosign verify --certificate-identity …`.
- **Files:** `release.yml` additions (`id-token: write` only in this job), SBOM attached as attestation.
- **Accept:** `cosign verify` with a **pinned identity + issuer** succeeds for CI images and fails for a locally pushed one · SBOM downloadable per digest.
- **Verify:** `cosign verify --certificate-identity-regexp '^https://github.com/ravin00/hookrelay/.github/workflows/release.yml@refs/heads/main$' --certificate-oidc-issuer https://token.actions.githubusercontent.com <image@digest>` · `cosign verify-attestation --type spdxjson …`.
- **Docs:** `docs/supply-chain.md`.

### PR-44 · Kyverno admission + PSS `restricted` — repo `platform-gitops` (+ chart fixes in `hookrelay`)
- **Branch:** `feat/44-kyverno-admission` — `feat(sec): kyverno verifyImages and pod security restricted`
- **Learn first:** Kyverno `verifyImages` + `ClusterPolicy` audit→enforce rollout · Pod Security Admission labels.
- **Files:** `apps/kyverno/`, `policies/{verify-images,restrict-registries,no-latest}.yaml`, namespace labels `pod-security.kubernetes.io/enforce: restricted`, chart `securityContext` fixes.
- **Accept:** run in **audit** first, fix violations, then **enforce** · unsigned image ⇒ admission denied (demo with `kubectl run`) · image signed by *other* identity ⇒ denied · PSS restricted pods start · Kyverno itself has resource limits + failure policy decision documented (fail-open vs fail-closed for kube-system).
- **Verify:** `kubectl run bad --image=<unsigned-ecr-image>` ⇒ denied message captured · `kubectl get cpol` · `kubectl get policyreport -A`.
- **Docs:** failing-build/admission demo in `docs/supply-chain.md`.

### PR-45 · NetworkPolicies: default-deny + egress allow-lists
- **Branch:** `feat/45-networkpolicy` — `feat(sec): default-deny networkpolicies with egress cidr exceptions`
- **Learn first:** K8s NetworkPolicy docs (`ipBlock.except`) · CNI support for policy (confirm yours enforces it).
- **Files:** gitops `networkpolicies/`; dispatcher egress: DNS, Postgres, Redis, `0.0.0.0/0` **except** `10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, 100.64.0.0/10`.
- **Accept:** from a debug pod in `hookrelay` ns, `curl 169.254.169.254` and VPC IPs time out; allowed paths work · ingest has no egress except Postgres/Redis/OTel.
- **Verify:** `kubectl exec -n hookrelay deploy/netshoot -- curl -m3 http://169.254.169.254/latest/meta-data/` (must fail) · positive controls succeed.
- **Docs:** `docs/network-policy.md`.

### PR-46 · SOPS + age secrets; encrypt endpoint secrets at rest
- **Branch:** `feat/46-sops-envelope-secrets` — `feat(sec): sops+age in gitops; aes-gcm encryption of endpoint secrets`
- **Learn first:** SOPS + age README · Go `crypto/cipher` AES-GCM (nonce rules!) · envelope encryption (data key vs key-encryption key).
- **Files:** `platform-gitops/.sops.yaml`, encrypted secret manifests + Argo CD KSOPS/helm-secrets (pick one), `internal/secretbox/*`, migration `000005` (`secret_ciphertext`, `key_id`), backfill, key-rotation test.
- **Accept:** no plaintext secret in Git (`gitleaks` clean) · DB dump contains no raw endpoint secrets · nonce never reused (test) · rotation of KEK re-encrypts without downtime · ADR records when Vault would become justified.
- **Verify:** `gitleaks detect --no-git -v` · `go test -race ./internal/secretbox/...` · `psql -c "select secret_ciphertext from endpoints limit 1"` is not recognizable.
- **Docs:** ADR-013; resolves the PR-21 interim-secret debt.

### PR-47 · SSRF/IMDS audit, rebinding proof → **v1.2**
- **Branch:** `test/47-ssrf-audit` — `test(sec): ssrf end-to-end audit incl. dns rebinding and redirects; tag v1.2.0`
- **Learn first:** DNS rebinding TOCTOU (why validate-then-connect fails) · IMDSv2 hop-limit behavior · your own PR-07 code with fresh eyes.
- **Files:** `test/security/ssrf_test.go` (rebinding DNS server fixture returning public then 169.254.169.254), redirect-to-metadata test, IPv6/mapped/numeric-literal corpus into fuzz seed, in-cluster demo script, `platform-infra` check that all instances have `http_tokens=required` (policy test).
- **Accept:** every attack in the table is blocked at the layer expected and **logged** · a pod-level test shows IMDS unreachable · seeded-corpus fuzz runs 5 min in CI nightly.
- **Verify:** `go test -race -tags=security ./test/security/...` · `go test -fuzz=FuzzValidateURL -fuzztime=5m ./internal/ssrf/` · `conftest test plan.json -p policy/` (IMDSv2 rule).
- **Docs:** threat-model residual-risk table updated; Article #8 + recorded failing-build demo.

**Phase 5 documentation deliverables**

| Doc | PR |
|---|---|
| **`threat-model.md`** (STRIDE) | PR-41, updated PR-47 |
| `supply-chain.md` (+ demo) | PR-43, PR-44 |
| `network-policy.md` | PR-45 |
| ADR-013 secrets | PR-46 |
| Article #8 | PR-47 |

---

# Phase 6 — HA, Canary & Chaos Game Days (v1.3 by 31 Oct 2027)

**Goal.** Measured resilience: HA control plane, canaries that auto-roll-back, and five blameless postmortems whose fixes are merged.

**You will learn:** kubeadm HA (stacked etcd, control-plane endpoint), etcd snapshot/restore, PodDisruptionBudgets, topology spread, Argo Rollouts + `AnalysisTemplate`, chaos method (steady state → hypothesis → blast radius → abort), CNPG failover/switchover, blameless postmortem writing.

```mermaid
flowchart TB
  CL["Clients"] --> LB["Gateway / LB"]
  subgraph AZs["3 AZs (failure domains)"]
    subgraph AZa["AZ a"]
      CPa["CP 1 + etcd"]
      Wa["worker"]
    end
    subgraph AZb["AZ b"]
      CPb["CP 2 + etcd"]
      Wb["worker"]
    end
    subgraph AZc["AZ c"]
      CPc["CP 3 + etcd"]
      Wc["worker"]
    end
  end
  KAPI["API endpoint (NLB or kube-vip)"] --- CPa & CPb & CPc
  LB --> ROL
  subgraph ROL["Argo Rollouts canary"]
    STABLE["stable 90%"]
    CAN["canary 10%"]
    AN["AnalysisTemplate: 5xx rate, delivery p99"]
  end
  CAN -->|"bad metrics ⇒ auto-abort"| STABLE
  PGP[("CNPG primary AZ a")] -. "failover" .-> PGR[("replica AZ b")]
  RED[("Redis")]
  subgraph GD["Game-day controller (you)"]
    F1["500 storm"]; F2["slow-loris tenant"]; F3["kill Redis"]; F4["kill PG primary"]; F5["bad deploy"]
  end
  F1 & F2 --> CHS["chaos-sink"]
  F3 --> RED
  F4 --> PGP
  F5 --> CAN
```
Cost guard: 3 CP + LB breaks the ≤ $50 ceiling. Run the HA topology **time-boxed** (apply for the measurement + game days, then return to 1 CP) unless you accept the extra cost in ADR-014.

### PR-48 · HA control plane (time-boxed) — repo `platform-infra`
- **Branch:** `infra/48-ha-control-plane` — `infra(k8s): 3-cp stacked-etcd topology with measured before/after`
- **Learn first:** kubeadm "High Availability" + stacked etcd topology · `etcdctl snapshot save/restore` · NLB vs kube-vip (cost).
- **Files:** `modules/ec2-k8s-cluster` variable `control_plane_count`, endpoint (NLB or kube-vip), `docs/ha-measurements.md`, `docs/runbooks/etcd-restore.md`.
- **Accept:** kill one CP ⇒ API stays available (measured gap in seconds) · etcd snapshot restore rehearsed · **rolling minor-version `kubeadm upgrade` done with timings** · cost delta stated.
- **Verify:** `kubectl get nodes` during `aws ec2 stop-instances` on CP-1 · `ETCDCTL_API=3 etcdctl endpoint health --cluster` · `terraform plan` for return to 1 CP.
- **Docs:** ADR-014, measurements, runbook.

### PR-49 · PDBs, topology spread, shutdown tuning — repo `hookrelay`
- **Branch:** `feat/49-pdb-spread` — `feat(deploy): pdbs, topology spread, preStop and terminationGracePeriod`
- **Learn first:** PDB semantics (`minAvailable` vs `maxUnavailable`, evictions) · `topologySpreadConstraints` · how `terminationGracePeriodSeconds` interacts with your dispatcher drain (PR-09).
- **Files:** chart templates, values.
- **Accept:** `kubectl drain` of a node never drops ingest below 1 ready replica · dispatcher drain finishes in < grace period (measured) · no 5xx during a rolling restart under k6 load.
- **Verify:** `helm lint && helm template … | kubeconform -strict` · k6 running while `kubectl drain <node> --ignore-daemonsets --delete-emptydir-data` · error rate = 0.
- **Docs:** chart README.

### PR-50 · Argo Rollouts canary + AnalysisTemplate — repos `platform-gitops`, `hookrelay`
- **Branch:** `feat/50-rollouts-canary` — `feat(delivery): argo rollouts canary gated on error rate and delivery latency`
- **Learn first:** Argo Rollouts "Canary" + "Analysis" + Prometheus provider.
- **Files:** `Rollout` replacing `Deployment` for ingest/dispatcher, `AnalysisTemplate`s (PromQL from Phase 4 SLIs), Gateway API traffic routing plugin or replica-based weights (pick, record).
- **Accept:** good release promotes 10→50→100 automatically · bad release (injected 5xx or +3 s latency) aborts and rolls back with no manual step · analysis thresholds trace back to `slo.md`.
- **Verify:** `kubectl argo rollouts get rollout ingest -w` · deploy `bad-build` tag ⇒ status `Degraded → aborted`.
- **Docs:** `docs/delivery.md` updated.

### PR-51 · Game-day framework + Game Day 1: downstream 500 storm
- **Branch:** `docs/51-gameday-1-500-storm` — `docs: game day template; gd1 downstream 500 storm; postmortem 1`
- **Learn first:** Google SRE Book "Postmortem Culture" · Principles of Chaos Engineering.
- **Files:** `docs/gamedays/TEMPLATE.md` (steady state, hypothesis, blast radius, abort conditions, timeline, results), `docs/postmortems/2027-09-gd1.md`, follow-up fix PRs.
- **Accept:** hypothesis written *before* the run (breakers open, healthy-tenant p99 unchanged, no retry storm against the sink) · observed results with graph screenshots · ≥ 1 action item merged · postmortem is blameless, has timeline + contributing factors + action items with owners/dates.
- **Verify:** run `chaos-sink` profile `500-storm` + k6; capture dashboards; alerts fired as designed (or the gap is a finding).
- **Docs:** template, postmortem #1.

### PR-52 · Game Day 2: slow-loris tenant (10 s)
- **Branch:** `docs/52-gameday-2-slow-tenant` — `docs: gd2 slow tenant; postmortem 2`
- **Learn first:** re-read ADR-010 + PR-29 benchmark.
- **Files:** `docs/postmortems/2027-09-gd2.md`, fixes.
- **Accept:** noisy delta < 50 ms p99 **in production-like staging**, or the finding + fix is merged · worker saturation graph attached.
- **Verify:** k6 `noisy.js` + chaos profile `slowloris`.
- **Docs:** postmortem #2 (+ Article #10 material).

### PR-53 · Game Day 3: Redis loss
- **Branch:** `docs/53-gameday-3-redis` — `docs: gd3 redis loss; postmortem 3`
- **Learn first:** Redis persistence (RDB/AOF) vs your "Redis is rebuildable" stance.
- **Files:** `docs/postmortems/2027-09-gd3.md`, fixes (e.g., relay auto-resync on empty streams).
- **Accept:** `kubectl delete pod redis-0` + PVC wipe ⇒ **zero lost events**, bounded duplicates, time-to-recover measured · alert `QueueLagHigh` fires and links runbook.
- **Verify:** SQL reconciliation: `select count(*) from outbox where status='delivered'` vs k6 sent count.
- **Docs:** postmortem #3.

### PR-54 · Game Day 4: PostgreSQL primary failover
- **Branch:** `docs/54-gameday-4-pg-failover` — `docs: gd4 postgres primary failover; postmortem 4`
- **Learn first:** CNPG failover/switchover docs · `pg_stat_replication`.
- **Files:** `docs/postmortems/2027-09-gd4.md`, runbook `pg-failover.md` validated.
- **Accept:** primary killed under load ⇒ ingest 503s during the gap (never silent loss), recovery time = RTO measured (target ≤ 30 min, expect seconds) · RPO = 0 acknowledged events lost (reconcile client-side acks vs DB) · feeds Flagship B numbers.
- **Verify:** `kubectl delete pod hookrelay-db-1 --grace-period=0 --force` during k6; reconcile counts.
- **Docs:** postmortem #4.

### PR-55 · Game Day 5: bad deploy rollback
- **Branch:** `docs/55-gameday-5-bad-deploy` — `docs: gd5 bad deploy auto-rollback; postmortem 5`
- **Learn first:** re-read PR-50 analysis thresholds.
- **Files:** `docs/postmortems/2027-10-gd5.md`.
- **Accept:** bad image auto-aborted by canary analysis within the documented window; user impact quantified from SLO report; if analysis was too slow/lenient, thresholds tuned in a merged PR.
- **Verify:** `kubectl argo rollouts get rollout … ` timeline + Grafana snapshot.
- **Docs:** postmortem #5.

### PR-56 · Retrospective, uptime history → **v1.3**
- **Branch:** `docs/56-v1.3-retro` — `docs: v1.3 retrospective, uptime/slo history; tag v1.3.0`
- **Learn first:** your own CV bullet template (roadmap §15–18) — fill **only measured** numbers.
- **Files:** `docs/retro-year1.md`, `docs/slo-reports/` roll-up, README final (benchmarks, SLO table, postmortem index), cost actuals vs ceiling.
- **Accept:** 5 postmortems published with merged follow-ups · ≥ 6 months uptime history · CV bullets filled with `[X]/[Y]/[Z]` from real data.
- **Verify:** `ls docs/postmortems | wc -l` ≥ 5 · `make slo-report` for each month.
- **Docs:** Article #11/#12 inputs.

**Phase 6 documentation deliverables**

| Doc | PR |
|---|---|
| ADR-014 HA cost/benefit, `ha-measurements.md` | PR-48 |
| Runbooks: etcd-restore, pg-failover (validated) | PR-48, PR-54 |
| `docs/gamedays/TEMPLATE.md` | PR-51 |
| Postmortems #1–#5 | PR-51 … PR-55 |
| Retro + final README | PR-56 |

---

## Appendix — risks to the schedule

- **v0.1 by 20 Dec is ~2.5 weeks for 10 PRs** while also doing CKA study. Protect PR-01…PR-06 first; PR-08/09 can slip to Christmas buffer (W6) without breaking the v0.1 *meaning* (durable outbox + signed + SSRF-safe delivery).
- **AWS cost creep:** ≈ $48/mo for t4g.medium + 2×t4g.small before EBS/IPv4/S3. Verify with the AWS Pricing Calculator in PR-16 and use `hack/aws-pause.sh` in idle weeks. Prometheus + Loki + Tempo in Phase 4 will not fit on the small nodes without a bigger worker; budget it in PR-35.
- **Argo CD + secrets interim (PR-21→PR-46):** plaintext-adjacent handling is explicit debt, tracked in an issue.
