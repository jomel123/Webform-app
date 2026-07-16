# Webform Builder & Submission Platform

Multi-tenant form builder with immutable versioning, server-side validation, audit logging, and burst-tolerant submission ingestion. Built with **Go 1.24** and **PostgreSQL 16**.

## Features

- **Multi-tenant API** with bcrypt-hashed API keys and SHA-256 indexed lookup
- **Immutable form versioning** — publish creates snapshots; draft edits never affect live forms
- **Server-side validation** derived from dynamic JSONB field definitions
- **Idempotent submissions** via `Idempotency-Key` header
- **Per-form rate limiting** (configurable token bucket)
- **Audit trail** for create, update, publish, and submit actions
- **Version history** endpoint for published form snapshots
- **Structured logging** with request IDs and JSON output in production
- **Health / ready / metrics** endpoints for observability
- **13 versioned SQL migrations** with up/down support via golang-migrate

## Quick Start

### 1. Configure environment

```bash
make setup          # copies .env.example → .env
# Edit .env — set POSTGRES_PASSWORD and other secrets
```

### 2. Start everything

```bash
make run
```

This starts PostgreSQL, runs migrations, and launches the API at `http://localhost:8080`.

### 3. Run the demo

```bash
chmod +x scripts/demo.sh
make demo
```

## Project Structure

```
cmd/
  server/           # HTTP API entrypoint
  migrate/          # Database migration CLI
  loadgen/          # Burst load generator
internal/
  api/              # HTTP handlers, middleware, routing
  config/           # Centralized environment configuration
  domain/           # Models, validation, sanitization
  platform/
    crypto/         # API key hashing and generation
    database/       # Connection pool management
    logger/         # Structured slog setup
  repository/       # Data-access interfaces + PostgreSQL impl
  service/          # Business logic (forms, submissions, audit)
  ratelimit/        # Per-form token bucket
migrations/         # 13 versioned SQL migrations (up + down)
docs/
  openapi.yaml      # OpenAPI 3.0 specification
test/
  integration/      # End-to-end tests
.github/workflows/  # CI pipeline
```

## API Overview

| Type | Method | Path |
|------|--------|------|
| System | GET | `/health`, `/ready`, `/metrics` |
| Admin | POST | `/api/v1/forms` |
| Admin | GET/PUT | `/api/v1/forms/{id}` |
| Admin | POST | `/api/v1/forms/{id}/publish` |
| Admin | GET | `/api/v1/forms/{id}/versions` |
| Admin | GET | `/api/v1/forms/{id}/submissions` |
| Admin | GET | `/api/v1/forms/{id}/submissions/export` |
| Admin | GET | `/api/v1/audit-logs` |
| Public | GET | `/public/forms/{id}` |
| Public | POST | `/public/forms/{id}/submit` |

See [docs/openapi.yaml](./docs/openapi.yaml) for the full specification.

## Authentication

Admin endpoints require `X-API-Key` or `Authorization: Bearer <key>`.

API keys are stored as **bcrypt hashes** — never in plaintext. A demo key is seeded by migration `000013` (value configured in `.env` as `DEMO_API_KEY`).

## Environment Variables

All configuration lives in `.env` (see `.env.example` for the full list):

| Variable | Required | Description |
|----------|----------|-------------|
| `DATABASE_URL` | Yes | PostgreSQL connection string |
| `PORT` | No | HTTP listen port (default: `8080`) |
| `APP_ENV` | No | `development` / `production` |
| `LOG_LEVEL` | No | `debug` / `info` / `warn` / `error` |
| `CORS_ALLOWED_ORIGINS` | No | Comma-separated origins or `*` |
| `RATE_LIMIT_REQUESTS` | No | Submissions per form per window |
| `RATE_LIMIT_WINDOW_SECONDS` | No | Rate limit window in seconds |
| `MAX_REQUEST_BODY_BYTES` | No | Max request body size |
| `DEMO_API_KEY` | No | Demo account API key for seed migration |

**Never commit `.env`** — it is gitignored. Only `.env.example` is tracked.

## Database Migrations

```bash
make migrate          # apply all pending migrations
make migrate-down     # roll back one migration
make migrate-version  # show current version
```

Migrations are split into 13 incremental steps:

| # | Migration | Purpose |
|---|-----------|---------|
| 001 | `enable_extensions` | pgcrypto |
| 002 | `create_accounts` | Tenant accounts |
| 003 | `create_api_keys` | Hashed API key storage |
| 004 | `create_forms` | Form drafts |
| 005 | `create_form_versions` | Immutable snapshots |
| 006 | `forms_published_fk` | Published version FK |
| 007 | `create_submissions` | Submission data |
| 008–010 | `indexes_*` | Performance indexes |
| 011 | `create_audit_logs` | Audit trail |
| 012 | `create_webhook_subscriptions` | Webhook infrastructure |
| 013 | `seed_demo_account` | Development seed data |

## Tests

```bash
make test              # Unit tests (no database)
make test-integration  # Integration tests (requires postgres + migrations)
make lint              # go vet + fmt check
```

## Load Test

```bash
make loadgen FORM_ID=<uuid>
```

## Documentation

- [ARCHITECTURE.md](./ARCHITECTURE.md) — System design and scale analysis
- [TRADEOFFS.md](./TRADEOFFS.md) — Key decisions and rejected alternatives
- [docs/openapi.yaml](./docs/openapi.yaml) — API specification
- [CONTRIBUTING.md](./CONTRIBUTING.md) — Development guidelines
