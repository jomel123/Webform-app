# Webform Builder & Submission Platform — Architecture

## Overview

A multi-tenant platform that lets customers design web forms visually, publish immutable versions, embed them on public websites, and collect submissions at scale. The system separates **draft editing** from **published serving**, ties every submission to an exact form version, and is designed to absorb bursty public traffic without losing data or degrading tenant isolation.

```mermaid
flowchart TB
    subgraph Admin["Admin Path (authenticated)"]
        Builder[Form Builder UI]
        AdminAPI[Admin API - Go]
        Builder --> AdminAPI
    end

    subgraph Public["Public Path (anonymous)"]
        Embed[Embedded Form Widget]
        PublicAPI[Public API - Go]
        Embed --> PublicAPI
    end

    subgraph Edge["Edge Layer (designed, not built)"]
        CDN[CDN / WAF]
        LB[Load Balancer]
    end

    subgraph Ingest["Submission Ingestion"]
        RL[Rate Limiter - Redis]
        Val[Server-side Validator]
        Queue[Submission Queue - Kafka]
    end

    subgraph Storage["Durable Storage"]
        PG[(PostgreSQL)]
        S3[S3 - exports / attachments]
    end

    subgraph Read["Submission Access"]
        ReadAPI[Read API + cursor pagination]
        Export[Async CSV export worker]
    end

    CDN --> LB
    LB --> PublicAPI
    LB --> AdminAPI

    AdminAPI --> PG
    PublicAPI --> RL
    RL --> Val
    Val --> Queue
    Queue --> PG

    ReadAPI --> PG
    Export --> PG
    Export --> S3
```

---

## End-to-End Request Flows

### 1. Form creation & publishing (admin)

1. Customer authenticates with `X-API-Key` (tenant-scoped).
2. `POST /api/v1/forms` stores a **draft** definition as JSONB in `forms.draft_definition`.
3. Customer edits draft freely; live traffic is unaffected because published forms read from `form_versions`, not the draft.
4. `POST /api/v1/forms/{id}/publish` runs in a **single transaction**:
   - Snapshots `draft_definition` into a new immutable row in `form_versions`.
   - Sets `forms.published_version_id` to that version.
5. Re-publishing increments `version_number`; prior versions and their submissions remain intact.

### 2. Public form serving

1. Browser requests `GET /public/forms/{id}`.
2. API loads the **published version** via `forms.published_version_id → form_versions`.
3. Definition is sanitized (HTML escaped) before JSON response.
4. Client renders fields dynamically and runs client-side validation + conditional visibility (UX only; never authoritative).

**At scale:** published definitions are cached in Redis (TTL ~60s, invalidated on publish). CDN caches `GET` responses with short TTL + `ETag` keyed on `version_id`.

### 3. Submission ingestion (the hot path)

1. `POST /public/forms/{id}/submit` receives JSON payload.
2. **Rate limiter** checks per-form token bucket (Redis sliding window in production; in-memory in working slice).
3. Load published `form_version` definition.
4. **Server-side validation** re-derived from definition (required fields, types, options, conditional visibility, unknown-field rejection).
5. **Durability path (designed):**
   - API acknowledges only after message is committed to **Kafka** (or SQS).
   - Consumer writes to PostgreSQL with idempotency key.
   - On consumer failure, message is retried; dead-letter queue for poison pills.
6. **Durability path (built slice):** synchronous PostgreSQL insert in a transaction with `ON CONFLICT` idempotency — simpler, correct for moderate load; Kafka layer is designed but not wired.

```mermaid
sequenceDiagram
    participant User
    participant API
    participant Redis
    participant Kafka
    participant Worker
    participant PG

    User->>API: POST /submit
    API->>Redis: rate limit check
    API->>API: validate against form_version
    API->>Kafka: produce (acks=all)
    Kafka-->>API: committed
    API-->>User: 201 Created

    Kafka->>Worker: consume
    Worker->>PG: INSERT submission (idempotent)
    PG-->>Worker: ok
    Worker->>Kafka: commit offset
```

---

## Data Model

### Why JSONB for dynamic schemas

User-defined forms have arbitrary fields. Alternatives considered:

| Approach | Pros | Cons |
|----------|------|------|
| EAV (entity-attribute-value) | Fully relational | Painful queries, slow at volume |
| Per-form tables | Fast per-form reads | Operational nightmare at scale |
| Document store (MongoDB) | Natural fit | Weaker multi-tenant joins, export queries |
| **JSONB in PostgreSQL** | Flexible schema + GIN indexes + SQL joins | Validation in app layer |

**Choice:** JSONB for both `form_versions.definition` and `submissions.data`, with GIN indexes on submission data for field-level filtering.

### Core tables

```
accounts
  id, name, api_key

forms
  id, account_id, name, status, draft_definition (JSONB),
  published_version_id → form_versions

form_versions (immutable)
  id, form_id, version_number, definition (JSONB), published_at

submissions
  id, account_id, form_id, form_version_id, data (JSONB),
  client_ip, idempotency_key, created_at
```

### Version integrity guarantee

- Submissions store `form_version_id`, not just `form_id`.
- Editing draft or re-publishing creates a **new** `form_versions` row; existing submissions are never re-validated or mutated.
- Querying submissions for analytics always joins through `form_version_id` so historical data is interpreted with the schema that was live at submission time.

### Indexing strategy for large submission volumes

- `(form_id, created_at DESC)` — paginated listing
- `(form_version_id)` — version-scoped counts
- `GIN (data)` — `data->>'field' = 'value'` filters
- **At scale:** partition `submissions` by `form_id` hash or time range; read replicas for listing/export; keyset pagination (`WHERE created_at < $cursor`) instead of OFFSET for deep pages.

---

## Meeting Scale, Reliability & Security Requirements

### Bursty public load

| Mechanism | Role |
|-----------|------|
| Stateless API replicas | Horizontal scale behind ALB |
| Kafka buffer | Absorbs spikes; API returns fast after queue ack |
| Redis rate limiting | Per-form abuse protection without hitting DB |
| CDN + edge caching | Offloads published form GETs |
| Connection pooling (pgxpool) | Efficient DB connections under concurrency |

The submission API is designed to do **minimal work synchronously**: validate, enqueue, respond. Heavy work (spam scoring, webhooks, email notifications) runs in consumers.

### No lost submissions

1. **Idempotency keys** (`Idempotency-Key` header) — safe client retries.
2. **Kafka `acks=all`** — message replicated before 201 response (designed).
3. **Consumer retries + DLQ** — transient DB failures don't drop messages.
4. **Built slice:** synchronous PG write with unique `(form_id, idempotency_key)` — durable on single-node Postgres; queue layer is the scale-out path.

### Multi-tenancy & isolation

- Every admin query filters by `account_id` derived from API key (never from client-supplied IDs alone).
- Submissions inherit `account_id` from the form at write time.
- Rate limits are per-form; noisy tenants can be further throttled per-account via Redis keys.
- **At scale:** separate Kafka topics or consumer groups per tenant tier; optional noisy-neighbor circuit breakers.

### Correctness under failure

- Publish is transactional (version insert + pointer update).
- Submission insert is idempotent.
- Form version immutability prevents retroactive schema corruption.
- API instances are stateless; failure of one instance doesn't affect in-flight queue messages.

### Security (user-generated content surface)

| Threat | Mitigation |
|--------|------------|
| XSS in form labels/help text | HTML-escape on store and on public serve (`SanitizeDefinition`) |
| XSS in submission data | Stored as JSON; rendered escaped in admin UI; never interpreted as HTML |
| SQL injection | Parameterized queries (pgx); no string-concatenated SQL |
| Schema injection | Reject unknown fields; validate types server-side |
| CSRF on public submit | Public endpoint is POST-only JSON; embed uses CORS |
| Abuse / spam | Per-form rate limiting; designed: honeypot fields, IP reputation, CAPTCHA hook |
| Tenant data leakage | `account_id` enforced on all admin reads |

---

## Technology Choices

| Component | Choice | Rationale |
|-----------|--------|-----------|
| API server | **Go** | Low latency, excellent concurrency, small images, strong for IO-bound ingestion |
| Primary database | **PostgreSQL 16** | JSONB + GIN, ACID, partitioning, mature ops story |
| Migrations | SQL files | Simple, reviewable, init via docker-entrypoint |
| HTTP router | chi | Lightweight, idiomatic middleware |
| DB driver | pgx/v5 | Native pg, connection pool, performance |
| Queue (designed) | **Kafka** | Durable, high-throughput buffer for submission spikes |
| Cache / rate limit (designed) | **Redis** | Distributed token buckets, published-form cache |
| Load balancer (designed) | ALB / nginx | TLS termination, health checks |
| Object storage (designed) | S3 | Large CSV exports, file upload fields |
| Container orchestration (designed) | Kubernetes (EKS) | Auto-scale API + consumers independently |

### Trade-offs acknowledged

- Synchronous PG writes in the slice are simpler but won't absorb extreme bursts — Kafka is the intended production path.
- In-memory rate limiter doesn't work across replicas — Redis required in production.
- JSONB filtering is good to ~millions of rows per form; beyond that, partitioning + read replicas + export pipelines.

---

## API Surface

### Admin (authenticated)

| Method | Path | Description |
|--------|------|-------------|
| POST | `/api/v1/forms` | Create form with draft definition |
| GET | `/api/v1/forms/{id}` | Get form + draft |
| PUT | `/api/v1/forms/{id}` | Update draft (does not affect published) |
| POST | `/api/v1/forms/{id}/publish` | Create immutable version |
| GET | `/api/v1/forms/{id}/submissions` | Paginated, filterable list |
| GET | `/api/v1/forms/{id}/submissions/export` | CSV export |

### Public (anonymous)

| Method | Path | Description |
|--------|------|-------------|
| GET | `/public/forms/{id}` | Published form definition |
| POST | `/public/forms/{id}/submit` | Submit with server-side validation |

---

## Built vs. Designed

### Built (working slice)

- [x] Go HTTP API with admin + public routes
- [x] PostgreSQL schema with accounts, forms, form_versions, submissions
- [x] Draft / published separation with immutable versions
- [x] Server-side validation from dynamic JSONB definitions
- [x] Conditional field visibility validation
- [x] Per-form rate limiting (in-memory token bucket)
- [x] Idempotent submissions via `Idempotency-Key`
- [x] Tenant isolation via API key → account_id
- [x] XSS sanitization of form definitions
- [x] Paginated submission listing + CSV export
- [x] Load generator (`cmd/loadgen`)
- [x] Unit tests (validation) + integration tests (version integrity, server validation)
- [x] Single-command run: `make run` (docker compose)

### Designed but not built

- [ ] Visual form builder UI (React)
- [ ] Kafka submission queue + async consumer workers
- [ ] Redis distributed cache and rate limiting
- [ ] CDN / WAF / TLS edge layer
- [ ] Read replicas and table partitioning
- [ ] Async large-scale CSV export to S3
- [ ] CAPTCHA / honeypot spam protection
- [ ] Webhook notifications on new submissions
- [ ] Kubernetes deployment manifests
- [ ] Observability stack (Prometheus, Grafana, structured tracing)
- [ ] File upload field type with virus scanning

---

## Deployment Topology (designed)

```
                    ┌─────────────┐
                    │   Route53   │
                    └──────┬──────┘
                           │
                    ┌──────▼──────┐
                    │  ALB + WAF  │
                    └──────┬──────┘
              ┌────────────┼────────────┐
              │            │            │
        ┌─────▼─────┐ ┌────▼────┐ ┌─────▼─────┐
        │ API (xN)  │ │ API (xN)│ │ API (xN)  │
        └─────┬─────┘ └────┬────┘ └─────┬─────┘
              │            │            │
        ┌─────▼────────────▼────────────▼─────┐
        │            Kafka Cluster             │
        └─────┬───────────────────────┬───────┘
              │                       │
        ┌─────▼─────┐           ┌─────▼─────┐
        │ Consumers │           │ Consumers │
        │   (xM)    │           │   (xM)    │
        └─────┬─────┘           └─────┬─────┘
              │                       │
        ┌─────▼───────────────────────▼─────┐
        │     PostgreSQL (primary + replicas) │
        └─────────────────────────────────────┘
              │
        ┌─────▼─────┐
        │   Redis   │
        └───────────┘
```

API and consumer pools scale independently: during a submission spike, add consumers without touching the API fleet.

---

## Implemented Infrastructure (v2)

The following production-readiness improvements are now in the codebase:

| Area | Implementation |
|------|----------------|
| **Configuration** | Centralized `internal/config` with `.env` loading via godotenv |
| **Secrets** | API keys stored as bcrypt hashes; SHA-256 digest for indexed lookup |
| **Migrations** | 13 versioned SQL files with golang-migrate (up/down) |
| **Logging** | Structured `slog` with request ID, duration, and status |
| **Observability** | `/health`, `/ready`, `/metrics` endpoints |
| **Audit** | `audit_logs` table + `/api/v1/audit-logs` endpoint |
| **Security** | Configurable CORS, request body size limits, security headers |
| **CI** | GitHub Actions with Postgres service + integration tests |
| **API docs** | OpenAPI 3.0 spec at `docs/openapi.yaml` |
| **Repository** | Interface-based store for testability and future backends |
