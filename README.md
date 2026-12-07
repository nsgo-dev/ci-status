# ci-status

A status page for the CI runs of public GitHub projects. A poller pulls
workflow runs from the GitHub Actions API into PostgreSQL, and a web page
shows success rates, run volume, durations, recent runs, and ingestion
health.

## Layout

- `cmd/server` — HTTP API, status page host, periodic sync scheduler
- `cmd/sync` — one-shot sync for local testing
- `internal` — GitHub client, ingestion, storage, metrics, API
- `web` — independent Vite + React + TypeScript frontend
- `docker-compose.yml` — local PostgreSQL service

## Quick start

Prerequisites: Go 1.27+, Node 24+, Docker (OrbStack or Docker Desktop),
and a GitHub token for live sync.

```sh
cp .env.example .env
# Set POSTGRES_PASSWORD in .env, then keep DATABASE_URL in sync with it.
docker compose up -d
make migrate
GITHUB_TOKEN=$(gh auth token) make sync-demo
make dev
```

Open http://localhost:8099.

## Checks

```sh
make build
make test
make web-install
make web-build
make web-test
```

`make test` and `make web-test` do not need a database, network, or token.
