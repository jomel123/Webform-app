# Database Migrations

This project uses [golang-migrate](https://github.com/golang-migrate/migrate) for versioned schema management.

## Migration Files

Each migration has paired `.up.sql` and `.down.sql` files:

```
000001_enable_extensions       — PostgreSQL extensions (pgcrypto)
000002_create_accounts         — Tenant accounts table
000003_create_api_keys         — Hashed API key storage with rotation support
000004_create_forms            — Form drafts with JSONB definitions
000005_create_form_versions    — Immutable published snapshots
000006_forms_published_fk      — Foreign key from forms → form_versions
000007_create_submissions      — Submission data with idempotency
000008_indexes_forms           — Forms table indexes
000009_indexes_form_versions   — Version history indexes
000010_indexes_submissions     — Submission query indexes (incl. GIN on JSONB)
000011_create_audit_logs       — Admin action audit trail
000012_create_webhook_subscriptions — Webhook infrastructure (future-ready)
000013_seed_demo_account       — Development seed data
```

## Commands

```bash
make migrate          # Apply all pending migrations
make migrate-down     # Roll back the last migration
make migrate-version  # Show current version
```

## Rules

1. **Never edit applied migrations** — create a new numbered file instead
2. **Every up must have a down** — rollbacks must be safe
3. **One concern per file** — keeps reviews and rollbacks simple
4. **Seed data last** — schema migrations first, seeds in the final migration

## Docker Integration

The `migrate` service in `docker-compose.yml` runs automatically before the API starts.
On first `make run`, all 13 migrations are applied in order.
