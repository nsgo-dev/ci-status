# ci-status architecture

ci-status is two Go modules. The root module is a server that polls the GitHub Actions API for one organization into PostgreSQL and serves a JSON API. The `web` module is an NSGo app, built to WebAssembly, that renders that API as a construction game. The server also hosts the built web app, so the page and the API share one origin.

## Code map

| Path | Responsibility |
| --- | --- |
| `cmd/server` | HTTP server, migrations at startup and the periodic sync scheduler |
| `cmd/sync` | One-shot sync CLI for backfills, demos and single repositories |
| `internal/config` | Environment configuration |
| `internal/github` | GitHub REST client: ETags, retries and rate-limit pauses |
| `internal/ingest` | Discovery, per-project and per-workflow sync, budgets and job sampling |
| `internal/store` | PostgreSQL queries and embedded migrations |
| `internal/metrics` | Success rate, percentiles, daily buckets and observatory figures |
| `internal/model` | Types shared by the store, metrics and API |
| `internal/api` | JSON API, the observatory and game aggregate, SEO files and static hosting |
| `web` | NSGo app module with its own `go.mod`, pinning NSGo and its `nsgo` tool |

## Boundaries

- The server computes every figure. The web app renders the API and computes no statistics of its own.
- Only public repositories of `DEMO_ORG` are stored or shown. Everything stored is served publicly, so a repository that stops being public is deleted with all its rows.
- A sync never blocks API reads. Each project sync has page, time and job budgets, and one failing project must not starve the others.
- The GitHub token comes from the environment only. It is never written to the database, the logs or the page.
- Every SQL query is parameterized.
- GitHub responses are untrusted input. Never build shell commands or file paths from them, and render them in the page as text.
- The `web` module does not import the root module. It sees the server only through the JSON API.

## Core flows

**Sync.** Every `SYNC_INTERVAL` the scheduler discovers the org's repositories and syncs a bounded set of them, least recently synced first. Each project sync reads its selected CI workflows' runs into `ci_logs` and `ci_metrics` and samples some jobs. See [Ingestion](docs/architecture/ingestion.md).

**Page.** The web app fetches `/api/observatory` from its own origin every 30 seconds. The response's `game` block holds the per-repository levels, streaks, boss and quests the page draws. See [Observatory and game](docs/architecture/observatory.md).

**Hosting.** `make web-build` links the NSGo web output as `web/dist/site`, which the server serves. Hashed assets are immutable, `index.html` and `nsgo.json` are revalidated by a content ETag, and precompressed `.br`/`.gz` files are served when the browser accepts them.

## Data and state

PostgreSQL holds all state, and only the ingest service writes it. Run rows are keyed by `(project_id, run_id)`, so repeated syncs never duplicate them. A project is keyed by GitHub's repository id, so a renamed repository stays one project. `sync_runs` records every pull attempt and is the source of the ingestion health the API reports.

## Verification

`make test` and `make web-test` need no database, network or token. Store tests run against PostgreSQL only when `CI_STATUS_TEST_DATABASE_URL` names a server, and are skipped otherwise. Visual changes to the page need a manual look in the browser.

## Subjects

| Document | When to read |
| --- | --- |
| [Ingestion](docs/architecture/ingestion.md) | Changing discovery, sync budgets, paging, re-runs or job sampling |
| [Observatory and game](docs/architecture/observatory.md) | Changing the API figures, the game aggregate or the page |
