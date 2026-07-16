# Deployment Guide

## Prerequisites

- Docker & Docker Compose (recommended), or
- Go 1.24+ and PostgreSQL 16+ (manual deployment)

## Docker Compose (Recommended)

```bash
cp .env.example .env
# Edit .env — change POSTGRES_PASSWORD and DEMO_API_KEY

make run
```

Services started:
1. **postgres** — PostgreSQL 16 with persistent volume
2. **migrate** — Runs all pending migrations, then exits
3. **api** — HTTP server on port 8080

## Manual Deployment

### 1. Database

```bash
createdb webform
export DATABASE_URL="postgres://user:pass@host:5432/webform?sslmode=require"
make migrate
```

### 2. Application

```bash
export DATABASE_URL="..."
export APP_ENV=production
export LOG_LEVEL=info
export CORS_ALLOWED_ORIGINS="https://your-app.example.com"
./bin/server
```

### 3. Health Checks

| Endpoint | Purpose | Expected |
|----------|---------|----------|
| `GET /health` | Liveness | 200 |
| `GET /ready` | Readiness (DB) | 200 |
| `GET /metrics` | Runtime stats | 200 |

Configure your load balancer or orchestrator to use `/ready` for readiness probes.

## Production Checklist

- [ ] Change `POSTGRES_PASSWORD` to a strong random value
- [ ] Set `APP_ENV=production` for JSON logging
- [ ] Restrict `CORS_ALLOWED_ORIGINS` to your domains
- [ ] Use `sslmode=require` in `DATABASE_URL`
- [ ] Rotate `DEMO_API_KEY` or remove seed migration in production
- [ ] Set resource limits on the API container
- [ ] Configure backup for the `pgdata` volume

## Environment Variables

See `.env.example` for the complete list. Minimum required:

```
DATABASE_URL=postgres://...
PORT=8080
```

## Scaling Notes

The current architecture is a single-node deployment. For horizontal scaling:

- Replace in-memory rate limiter with Redis
- Add a connection pooler (PgBouncer) in front of PostgreSQL
- Use read replicas for submission listing queries
- See [ARCHITECTURE.md](./ARCHITECTURE.md) for the full scale roadmap
