# ci-status

A status page for the CI runs of public GitHub projects. A poller pulls
workflow runs from the GitHub Actions API into PostgreSQL, and a web page
shows success rates, run volume, durations, recent runs, and ingestion
health.

## Layout

- `cmd/server` — HTTP API, status page host, periodic sync scheduler
- `cmd/sync` — one-shot sync for local testing and demos
- `internal/github` — GitHub REST client with ETag, retry, and rate-limit handling
- `internal/ingest` — discovery, paginated run ingestion, budgets, telemetry
- `internal/store` — PostgreSQL storage and embedded migrations
- `internal/metrics` — success rate, percentiles, daily buckets
- `internal/api` — JSON API and static page hosting
- `web` — independent Vite + React + TypeScript frontend
- `docker-compose.yml` — local PostgreSQL service

## Data model

| Table | Scope |
|---|---|
| `orgs` | organizations included in the metrics |
| `projects` | repositories, sync state, and the newest run ID seen |
| `ci_logs` | raw GitHub API payload for each run (jobs for failed runs) |
| `ci_metrics` | one derived row per run: status, conclusion, duration, and counters |
| `sync_runs` | one row per pull attempt: pages, requests, rows seen/inserted/updated, duration |

## Ingestion

Every sync tick discovers the configured org, then syncs a bounded set of
enabled projects, least recently synced first. Each project sync:

- takes a PostgreSQL advisory lock, so the server and the CLI cannot sync the
  same project at the same time;
- fetches page 1 with an ETag; a `304` ends the sync without writes;
- pages through runs until a short page, a page entirely older than the
  project watermark, or the page budget (default 3 pages per tick);
- upserts each run into `ci_logs` and `ci_metrics` under
  `(project_id, run_id)`, so repeated syncs do not duplicate rows;
- fetches jobs only for failed runs, capped per sync, to keep request counts
  bounded;
- records the attempt in `sync_runs` and advances `last_synced_at` even when
  it fails, so one bad project cannot starve the others.

The GitHub runs listing exposes at most about 1,000 recent runs. The MVP does
not backfill further back than that; the watermark keeps new runs flowing.
A project sync that fails or hits its time budget still stores the pages it
finished and advances the watermark, so the next attempt resumes instead of
re-reading the same pages. The server uses `SYNC_TIMEOUT` per project; the
CLI defaults to a 5 minute budget for backfills.

## API

| Endpoint | Purpose |
|---|---|
| `GET /api/healthz` | database liveness |
| `GET /api/status` | overall banner, 24h and 30d totals, sync freshness |
| `GET /api/projects` | per-project 24h/30d stats, daily buckets, last run, last sync |
| `GET /api/projects/{id}/metrics?days=30` | daily buckets and stats for one project |
| `GET /api/projects/{id}/runs?limit=20&offset=0` | recent runs for one project |
| `GET /api/runs?limit=20` | latest runs across projects |
| `GET /api/syncs?limit=20` | pull telemetry |

Banner thresholds use the 24-hour success rate over `success + failure`:
`>= 99%` operational, `>= 95%` degraded, otherwise outage. `cancelled`,
`skipped`, `neutral`, and `stale` runs count as other and do not enter the
rate. Ingestion is flagged unhealthy when the latest sync is older than
15 minutes or failed.

## Quick start

Prerequisites: Go 1.27+, Node 24+, Docker (OrbStack or Docker Desktop),
and a GitHub token for live sync.

```sh
cp .env.example .env
# Set POSTGRES_PASSWORD in .env and the password value in DATABASE_URL.
docker compose up -d
make migrate
GITHUB_TOKEN=$(gh auth token) make sync-demo
make dev
```

Open http://localhost:8099. `make dev` builds `web/dist` and serves it from
the Go server. Use `make sync-project PROJECT=owner/repo` for a single
repository, and `make web-build && make dev` after frontend changes.

## Checks

```sh
make build
make test
make web-install
make web-build
make web-test
```

`make test` and `make web-test` do not need a database, network, or token.
Database and API integration checks run as part of the local demo.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `DATABASE_URL` | — | PostgreSQL connection string |
| `GITHUB_TOKEN` | empty | required for sync; anonymous access is too limited |
| `ADDR` | `:8099` | HTTP listen address |
| `SYNC_INTERVAL` | `5m` | scheduler tick |
| `SYNC_PROJECT_LIMIT` | `6` | projects synced per tick |
| `SYNC_MAX_PAGES` | `3` | page budget per project per sync |
| `SYNC_TIMEOUT` | `60s` | time budget per project sync |
| `DEMO_ORG` | `nsgo-dev` | org discovered by the scheduler and `make sync-demo` |
| `WEB_DIR` | `web/dist` | built frontend directory |

The token is read from the environment only. It is never written to the
database, logs, or the page. PostgreSQL binds to `127.0.0.1` only.
