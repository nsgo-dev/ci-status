# ci-status

A status page for the CI runs of public GitHub projects. A poller pulls
workflow runs from the GitHub Actions API into PostgreSQL, and an NSGo web
app shows success rates, run volume, durations, recent runs, and ingestion
health.

## Layout

- `cmd/server` — HTTP API, status page host, periodic sync scheduler
- `cmd/sync` — one-shot sync for local testing and demos
- `internal/github` — GitHub REST client with ETag, retry, and rate-limit handling
- `internal/ingest` — discovery, paginated run ingestion, budgets, telemetry
- `internal/store` — PostgreSQL storage and embedded migrations
- `internal/metrics` — success rate, percentiles, daily buckets
- `internal/api` — JSON API and static hosting
- `web` — independent NSGo app (Go to WebAssembly) for the web target
- `docker-compose.yml` — local PostgreSQL service

## Data model

| Table | Scope |
|---|---|
| `orgs` | organizations included in the metrics |
| `projects` | repositories, default branch, and repository sync state |
| `project_workflows` | CI workflows, selection, and per-workflow sync state |
| `ci_jobs` | sampled job names, conclusions, and durations per run |
| `ci_logs` | raw GitHub API payload for each run (jobs for failed runs) |
| `ci_metrics` | one derived row per run: status, conclusion, duration, and counters |
| `sync_runs` | one row per pull attempt: pages, requests, rows seen/inserted/updated, duration |

## Ingestion

Every sync tick discovers the configured org, then syncs a bounded set of
enabled projects, least recently synced first. Each project sync:

- takes a PostgreSQL advisory lock, so the server and the CLI cannot sync the
  same project at the same time;
- reads the repository's default branch and workflows once per day, and
  selects CI workflows by file path (`ci.yml`, `test.yml`, `tests.yml`,
  `check.yml`, `build.yml`, `lint.yml`) or by a name word (`ci`, `test`,
  `tests`, `check`, `build`, `lint`, `verify`); a project with no match
  selects none and the page says so;
- syncs each selected workflow through its own runs endpoint, with its own
  ETag and watermark;
- pages through runs until a short page, a page entirely older than the
  workflow watermark, or the page budget (default 3 pages per tick);
- upserts each run into `ci_logs` and `ci_metrics` under
  `(project_id, run_id)`, so repeated syncs do not duplicate rows;
- fetches jobs only for failed runs, capped per sync, to keep request counts
  bounded;
- records each attempt in `sync_runs` and advances the workflow's
  `last_synced_at` even when it fails, so one bad project cannot starve the
  others.

Jobs are sampled separately so the page can show a run's parts without one
request per run: each workflow contributes the two newest runs per day over
the sample window (14 days) and failed runs, capped by `JOBS_PER_PROJECT`
per sync. A run's jobs are stored once and marked in
`ci_metrics.jobs_fetched_at`.

Statistics, the banner, daily bars, and recent runs use selected workflows
only. Workflow-scoped paging also keeps the newest 1,000 runs of a CI workflow
instead of sharing the repository-wide limit with triage and deployment
workflows. The selection is stored in `project_workflows.selected`; update it
there to add or remove a workflow.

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
| `GET /api/status?days=1` | overall banner, window totals, sync freshness, stored counts |
| `GET /api/projects?days=1` | per-project window stats, 30-day buckets, CI workflows, job durations, last run |
| `GET /api/projects/{id}/metrics?days=30` | daily buckets and stats for one project |
| `GET /api/projects/{id}/runs?limit=20&offset=0` | recent runs for one project |
| `GET /api/runs?limit=20` | latest runs across projects |
| `GET /api/syncs?limit=20` | pull telemetry |

Banner thresholds use the selected window's success rate over
`success + failure`: `>= 99%` operational, `>= 95%` degraded, otherwise
outage. `cancelled`, `skipped`, `neutral`, and `stale` runs count as other
and do not enter the rate or duration statistics. `days` accepts 1, 7, or 30.
Recent runs list completed runs from selected workflows only. Each workflow
carries a 30-day duration trend, the longest job components with their
median and average durations, and the jobs of its latest completed run. Ingestion is
flagged unhealthy when the latest sync is older than 15 minutes or failed.

## Frontend

`web` is an NSGo app module. Its `go.mod` requires NSGo v0.5.0 and pins
`github.com/nsgo-dev/nsgo/cmd/nsgo` as a tool, so `go tool nsgo` builds the
project's exact version without a global install. The app fetches the API
from its own origin, refreshes every 30 seconds, and has 24h, 7d, and 30d
windows.

The page is a dark dashboard: success rate, failed builds, and average
duration cards; the latest completed CI executions; ingestion progress,
stored records, and sync cadence; tracked projects, CI workflow count, and
the overall status; then one card per project with its CI workflows, daily
bars, and a daily table. Each workflow expands to a duration panel: a 30-day
median duration trend, the job components by median duration, and the jobs
of the latest completed run.

The web target writes `web/dist/ci-status-<version>-web`; `make web-build`
links it as `web/dist/site`, which the Go server serves. Hashed assets are
cached as immutable, `index.html` and `nsgo.json` are revalidated, and
`.br`/`.gz` files are served with their `Content-Encoding` when the browser
accepts them.

The build output is about 30 MB, mostly WebAssembly; the browser downloads it
once. NSGo's web target is an app platform, not a static site generator: the
page is one app entry, as this dashboard needs.

## Quick start

Prerequisites: Go 1.27.4+ and Docker (OrbStack or Docker Desktop). No Node
installation is needed; the first build downloads the pinned NSGo module.

```sh
cp .env.example .env
# Set POSTGRES_PASSWORD in .env and the password value in DATABASE_URL.
docker compose up -d
make migrate
GITHUB_TOKEN=$(gh auth token) make sync-demo
make dev
```

Open http://localhost:8099. `make dev` builds the NSGo web app and serves it
from the Go server. Use `make sync-project PROJECT=owner/repo` for a single
repository.

## Checks

```sh
make build
make test
make web-build
make web-test
```

`make test` and `make web-test` do not need a database, network, or token.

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
| `JOBS_PER_PROJECT` | `6` | job sample budget per workflow per sync |
| `DEMO_ORG` | `nsgo-dev` | org discovered by the scheduler and `make sync-demo` |
| `WEB_DIR` | `web/dist/site` | built NSGo app directory |

Step-level timings inside a job and every run's jobs are intentionally out of
scope; the sample gives recent parts and a trend without one request per run.

The token is read from the environment only. It is never written to the
database, logs, or the page. PostgreSQL binds to `127.0.0.1` only.
