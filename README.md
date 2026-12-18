<h1 align="center">ci-status</h1>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <a href="https://ci.nsgo.dev"><img alt="Live" src="https://img.shields.io/badge/Live-ci.nsgo.dev-2ea043"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/badge/license-Apache--2.0-blue"></a>
</p>

<p align="center">
  <a href="https://nsgo.dev"><img alt="Website" src="https://img.shields.io/badge/Website-nsgo.dev-0969da"></a>
  <a href="https://nsgo.dev/sponsors/"><img alt="Sponsors" src="https://img.shields.io/badge/Sponsors-nsgo.dev-ea4aaa?logo=githubsponsors&logoColor=white"></a>
</p>

<p align="center">
  A CI observatory for a public GitHub organization. It pulls GitHub Actions runs into PostgreSQL and shows them as a live construction game built with NSGo.
</p>

<p align="center">
  <img src="docs/showcase.gif" alt="The construction game with live GitHub Actions data">
</p>

## Features

- One building per repository, growing with its level, with workers on running jobs and fire on failures.
- A BUG boss while a default branch stays red, and a peace banner once it is fixed.
- Recent runs, repository streaks and health bars, daily quests and a seven-day heat grid.
- Success rates, durations, concurrency and findings for the organization's CI workflows.
- Polling within GitHub's rate limits, with page, time and job budgets per repository.
- Only public repositories are stored and shown, and the GitHub token never leaves the server's environment.

## Run locally

Requires Go 1.27.5 or newer and Docker. Node is not needed; the first build downloads the pinned NSGo module.

From the repository root:

```sh
cp .env.example .env
# Set POSTGRES_PASSWORD in .env and the password value in DATABASE_URL.
docker compose up -d
make migrate
GITHUB_TOKEN=$(gh auth token) make sync-demo
make dev
```

Open http://localhost:8099. `make dev` builds the NSGo web app and serves it from the Go server, which then keeps syncing on its own.

## Sync a repository

```sh
GITHUB_TOKEN=$(gh auth token) make sync-project PROJECT=owner/repo
```

The sync command refuses private repositories and stores nothing for them. Run `go run ./cmd/sync -h` for its other options, such as `-org`, `-all` and `-json`.

## Configuration

The server and the sync command read the environment, and the Makefile also loads `.env`.

| Variable | Default | Purpose |
| --- | --- | --- |
| `DATABASE_URL` | — | PostgreSQL connection string |
| `GITHUB_TOKEN` | empty | Required for sync; anonymous access is too limited |
| `ADDR` | `:8099` | HTTP listen address |
| `SYNC_INTERVAL` | `5m` | Scheduler tick |
| `SYNC_PROJECT_LIMIT` | `6` | Projects synced per tick |
| `SYNC_MAX_PAGES` | `3` | Page budget per project per sync |
| `SYNC_TIMEOUT` | `60s` | Time budget per project sync |
| `JOBS_PER_PROJECT` | `6` | Job sample budget per workflow per sync |
| `DEMO_ORG` | `nsgo-dev` | Organization that is synced and shown |
| `WEB_DIR` | `web/dist/site` | Built web app directory |

The page's description, share image and canonical URL are set under `web` in `web/nsgo.yaml`.

## Deployment

`docker build .` produces one image that serves the API and the web app from the same origin. The server runs migrations at startup, and the image also carries the sync command as `ci-status-sync`. It runs as UID 10001 and works with a read-only root filesystem.

Every push to `master` that passes the tests publishes `ghcr.io/nsgo-dev/ci-status:0.1.<run number>`. The public instance at https://ci.nsgo.dev picks up the newest tag on its own.

## Development

From the repository root:

```sh
make build
make test
make web-build
make web-test
```

`make test` and `make web-test` need no database, network or token. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code, and [CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request. Report vulnerabilities through [SECURITY.md](SECURITY.md), never in a public issue.

## License

Copyright 2026 nsgo-dev. Licensed under the [Apache License 2.0](LICENSE), and contributions are accepted under the same terms. The web build includes NSGo; see [NOTICE](NOTICE) and NSGo's own NOTICE for the third-party works it lists.
