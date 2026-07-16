# Contributing

## Prerequisites

- Go 1.24+
- Docker & Docker Compose
- `make`

## First-Time Setup

```bash
make setup        # creates .env from .env.example
make run          # starts postgres, runs migrations, launches API
```

## Development Workflow

1. **Create a feature branch** from `main`
2. **Make changes** following existing patterns in `internal/`
3. **Add migrations** if schema changes are needed:
   - Create paired `NNNNNN_name.up.sql` and `NNNNNN_name.down.sql` in `migrations/`
   - Never edit existing migration files that have been applied
4. **Run tests** before committing:
   ```bash
   make lint
   make test
   make test-integration
   ```
5. **Update docs** if API surface changes (`docs/openapi.yaml`, `README.md`)

## Code Conventions

- **Layered architecture**: `api` → `service` → `repository` → PostgreSQL
- **Interfaces** in `internal/repository/repository.go` for testability
- **Domain logic** stays in `internal/domain/` — no HTTP or SQL there
- **Configuration** via environment variables loaded in `internal/config/`
- **Secrets** never in source code — use `.env` (gitignored)
- **Structured logging** via `slog` — no raw `log.Printf` in new code

## Migration Guidelines

- Use sequential numbering: `000014_description.up.sql`
- Every `up` migration must have a corresponding `down`
- Keep migrations small and focused (one concern per file)
- Seed data goes in the last migration, never mixed with schema

## Environment Variables

Copy `.env.example` to `.env` and set your values. Required:

- `DATABASE_URL` — PostgreSQL connection string
- `POSTGRES_PASSWORD` — used by Docker Compose

Optional but recommended:

- `DEMO_API_KEY` — for local development and integration tests
