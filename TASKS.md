# Tasks

## CI-001 — CI status visualization MVP

- Status: Done (PR #1)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

Pull GitHub Actions runs for the public `nsgo-dev` org into PostgreSQL on a
schedule, and show a status page with 30-day success rates, run volume,
durations, recent runs, and ingestion health.

### Scope

In: org/project discovery, paginated run ingestion with watermark and budgets,
raw payload storage, per-run metrics, sync telemetry, JSON API, independent
web status page, local Docker PostgreSQL, live demo.

Out: non-Actions providers, private repos, webhooks, raw log text download,
page auth, public deployment, alerts, retention jobs, multi-node scheduling.

### Acceptance criteria

1. `docker compose up -d` leaves PostgreSQL healthy; migrations create
   `orgs`, `projects`, `ci_logs`, `ci_metrics`, `sync_runs`; `\dt` lists them.
2. `go build ./... && go test ./...` exit 0; also green under
   `env -u GITHUB_TOKEN` with no database, network, or token.
3. `cd web && npm ci && npm run build && npm test` exit 0; no network needed.
4. Pagination/watermark test: fake GitHub returns 3 pages (100/100/23);
   assert requested pages and stop condition; second sync is idempotent and
   does not duplicate `ci_metrics` or `ci_logs`.
5. Metrics test: fixed fixture asserts exact success rate, durations, p50/p95.
6. Live pull: `GITHUB_TOKEN=$(gh auth token) make sync-demo` syncs the demo
   project set under `nsgo-dev`; covers high volume (`nsgo`, `nsgo-game`),
   low volume (`kiln-app`, `homebrew-tap`), and zero runs (`nsgo-website`
   shows "no data"); `psql` counts match `sync_runs`.
7. Page evidence: screenshot of http://localhost:8099 shows overall status,
   30-day bars per project, run counts, success rate, durations, recent runs,
   and ingestion health; numbers match step 6 database queries.
8. Sync does not block reads: with a fake GitHub that sleeps 5s,
   `/api/status` still answers in under 1s; page/time budgets are recorded
   and end the sync cleanly.
9. Security: `git grep -nE 'ghp_|gho_|github_pat_|postgres://[^ ]*:[^ ]*@'`
   finds nothing; `.env` is ignored; `.env.example` has placeholders only;
   PostgreSQL binds to `127.0.0.1` only.
10. README reproduces the page from a fresh shell.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4, Node 26.14.0,
  npm 11.21.3.
  - `go build ./...` exit 0
  - `go test ./...` exit 0 (config package has 3 tests)
  - `npm ci` exit 0
  - `npm run build` exit 0
  - `npm test` exit 0 (1 test file, 1 test passed)
  - Tests use no database, network, token, or special environment.

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Acceptance items 1-10
  verified against build and test output, live `nsgo-dev` data, database
  counts, and a page screenshot. Commands and results are recorded in
  PR #1. No follow-up rounds.

## CI-002 — Replace the React frontend with an NSGo web app

- Status: Done (PR #2)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

Serve the same status page from an NSGo app on the web target (Go to
WebAssembly), keep the existing JSON API and PostgreSQL, and remove the
React, Vite, and npm toolchain.

### Scope

In: rewrite the page in NSGo with the same information (banner, tiles,
project strips, daily tables, recent runs, ingestion health), 30 second
refresh, light and dark appearance, narrow widths; same-origin API calls;
serve NSGo build output with correct MIME and cache headers; local demo.

Out: backend, API, schema, and sync changes; native or mobile packages;
TSX or React; pixel-perfect parity.

### Acceptance criteria

1. React and Vite files are gone, `package.json` and the npm lockfile are
   deleted, and building or serving the page needs no Node.
2. Root `go build ./... && go test ./...` pass.
3. `cd web && go build ./... && go test ./...` pass without a database,
   network, or token.
4. `make web-build` produces `web/dist/site` with `index.html`,
   `nsgo.json`, and `app.*.wasm`; `go.mod` pins
   `github.com/nsgo-dev/nsgo v0.5.0` as a tool.
5. The page shows the four banner states, four tiles, one card per project
   with a 30-day strip and daily table, 20 recent runs, and 10 ingestion
   rows; it stays usable at 375 pixels and 1440 pixels wide.
6. Data refreshes every 30 seconds; an API failure shows an error and
   keeps the previous snapshot.
7. Static responses use `application/wasm`, `Content-Encoding` for
   precompressed files, immutable caching for hashed assets, no caching
   for `index.html` and `nsgo.json`, and 404 for a missing asset with an
   extension.
8. Live data matches the database: the banner, project counts, and recent
   runs agree with `psql` queries after a sync.
9. No token, password, or local absolute path enters the commit;
   PostgreSQL still binds to `127.0.0.1` only.
10. README reproduces the page with Go and Docker only.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0
  (pinned by the web module's tool line). No Node, database, network, or
  token was needed.
  - root `go build ./...` exit 0; `go test -count=1 ./...` exit 0
  - `cd web && go build ./...` exit 0; `go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` exit 0 in 3.0 s, 33.6 MB output

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Acceptance items 1-10
  verified against build and test output, live data, static headers,
  screenshots at 1440/375/dark, and database counts. Commands and results
  are recorded in PR #2. No follow-up rounds.

## CI-003 — Scope the stats to each project's CI workflows

- Status: Done (PR #3)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

Make the page reflect each project's CI, not every workflow on every
branch. Select the project's CI workflows, sync runs per workflow, and
aggregate only those.

### Scope

In: workflow discovery and selection by workflow file path; per-workflow
sync with its own watermark and ETag; workflow id and path on metrics;
workflow breakdown in the API and page; default branch stored; migration
that only adds tables and columns; README semantics.

Out: changes to the sync transport, authentication, deployment, or the
GitHub client's retry policy; deleting existing rows.

### Acceptance criteria

1. A project's selected workflows are stored and default to `ci.yml`,
   `test.yml`, `tests.yml`, `check.yml`, `build.yml`, or `lint.yml` by
   path, or to a name word (`ci`, `test`, `tests`, `check`, `build`,
   `lint`, `verify`); a project with no match selects none and the page
   says so.
2. Runs are fetched through the workflow-scoped endpoint and each workflow
   keeps its own watermark and ETag; a test asserts the endpoint, pages,
   and stop condition.
3. Statistics, the banner, daily buckets, and recent runs include only
   selected workflows; a fixture with unrelated workflow failures does not
   change them.
4. The page shows each project's workflows with latest status, window
   success rate, and duration; numbers match database queries.
   The dashboard follows the supplied reference: colored success, failed
   build, and duration cards; a recent completed executions list; ingestion
   progress, stored records, and sync cards; tracked projects, workflow
   count, and overall status cards; 24h/7d/30d window tabs.
5. A project with no matching CI workflow shows that state explicitly.
6. The migration is additive and idempotent; existing rows remain, and
   reverting the change restores the previous scope.
7. Live demo: `nsgo` shows Test and Check; `kiln-app`, `homebrew-tap`,
   and `nsgo-game` show CI; projects without a matching workflow say so;
   the banner is computed from selected workflow runs only.
8. Root and web builds and tests pass; the NSGo web build passes; the page
   renders at 1440, 375, and dark.
9. No credentials or local absolute paths enter the commit.
10. README documents what counts as CI.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` exit 0; `go test -count=1 ./...` exit 0
  - `cd web && go build ./...` exit 0; `go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` exit 0 in 3.3 s, 33.7 MB output
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Acceptance items 1-10
  verified against unit tests, live workflow selection, API and database
  counts, migration reruns, and 1440/375/dark screenshots. Commands and
  results are recorded in PR #3. No follow-up rounds.

## CI-004 — Show CI job durations and their trend

- Status: Done (PR #4)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

Show the sub-parts of a CI run (its jobs) with their durations, and show
how the duration of a workflow and its jobs changes over time.

### Scope

In: a job table; a budgeted job sample per workflow (two runs per day plus
failures); job, component, and daily trend data in the API; an expandable
duration section per workflow in the page; README.

Out: step-level timings inside a job; every run's jobs; changing the run
sync scope or the GitHub retry policy.

### Acceptance criteria

1. A migration adds the job table and the jobs-fetched marker only; it is
   idempotent and deletes nothing.
2. Jobs are sampled per workflow: two runs per day over the sample window,
   plus failed runs, capped per project sync; tests assert the selection,
   the cap, and job upsert idempotency.
3. The API returns per workflow a daily duration trend, the longest job
   components, and the jobs of the latest completed run.
4. The page expands each workflow to show duration bars over days,
   horizontal component bars with their average durations, and the latest
   run's jobs with conclusions and durations.
5. Live demo: `nsgo` Test and Check expand with real components; numbers
   match `ci_jobs` and `ci_metrics` queries.
6. Job fetches are budgeted and recorded; they do not block the API.
7. Root and web builds and tests pass; the NSGo web build passes; 1440,
   375, and dark render correctly.
8. No credentials or local absolute paths in the commit.
9. README documents the job sampling window and trend definition.
10. Existing statistics and workflow selection are unchanged.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go build ./...` and `go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` exit 0 in 2.2 s, 33.7 MB output
  - `make migrate` applied 0004; no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Acceptance items 1-10
  verified against unit tests, live job/component/trend counts, migration
  reruns, and expanded 1440/375/dark screenshots. Commands and results are
  recorded in PR #4. No follow-up rounds.

## CI-005 — Show recent duration change in the executions feed

- Status: Done (PR #5)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

The recent executions feed shows each run's duration but not whether recent
CI is getting faster or slower. Add a duration trend across the recent
executions and a per-run comparison with the previous run of the same
workflow.

### Scope

In: a 30-run duration strip in the executions card; per-row delta against
the previous run of the same project and workflow; fetch 50 recent runs for
the strip and deltas; tests.

Out: new tables or API fields; changing the duration panels or workflow
scope.

### Acceptance criteria

1. The executions card shows a duration strip for the last 30 completed
   runs, oldest to newest, with heights proportional to duration and
   conclusion colors.
2. Each row shows the change against the previous run of the same workflow:
   slower, faster, or unchanged, with the amount.
3. Runs without a previous match or without a duration show no delta.
4. The list still shows the eight newest runs; the strip uses up to 50
   fetched runs.
5. Tests assert the strip and a slower/faster delta; root and web builds
   and tests pass; the NSGo build passes.
6. 1440, 375, and dark render without clipping.
7. No credentials or local absolute paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Verified the duration strip,
  per-row deltas, 1440/375/dark rendering, and the 30-minute ingestion
  window. Commands and results are recorded in PR #5. No follow-up rounds.

## CI-006 — Dot-matrix duration timeline with a scan pulse

- Status: Done (PR #6)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

Restyle the time-series charts after the supplied monitoring reference: a
monochrome dot matrix, a live clock, and a scanning highlight that moves
across the timeline.

### Scope

In: dot-matrix rendering for the recent executions strip and each
workflow's daily duration trend; a scan pulse; a live clock; monospace
labels; reduced-motion support; tests.

Out: changes to data, API, ingestion, or other cards; a full monochrome
restyle of the page.

### Acceptance criteria

1. Both time-series charts render as columns of dots whose filled height
   represents duration and whose empty dots stay faint.
2. A highlight moves across the columns on a loop, and the highlight
   transition is smooth; with reduced motion the highlight stays still.
3. The dashboard header shows a live clock that updates every second.
4. Labels for the duration chart use monospace uppercase technical style.
5. Hover/accessibility labels keep the date and duration values.
6. Existing data, deltas, components, and job panels are unchanged.
7. Root and web tests pass; the NSGo build passes; 1440, 375, and dark
   render correctly; no credentials or local paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` exit 0 in 3.1 s
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Verified the dot matrix,
  scan pulse, live clock, reduced-motion path, and 1440/375/dark rendering.
  Commands and results are recorded in PR #6. No follow-up rounds.

## CI-007 — Replace the looping scan with a one-time reveal

- Status: Done (PR #7)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

The looping scan band reads as gimmicky. Keep the dot-matrix charts, but
animate them one time as they appear, keep the live clock, and leave the
charts still afterwards.

### Scope

In: remove the scan pulse and its highlight band; reveal dot columns once
when the recent strip loads and when a workflow panel opens; keep dot
transitions for data updates; reduced-motion support; tests.

Out: data, API, layout, or other cards.

### Acceptance criteria

1. No looping highlight or movement after the one-time reveal.
2. The recent strip reveals its columns once on load; a workflow chart
   reveals once each time the panel opens.
3. Reduced motion skips the reveal.
4. Data updates still transition dot opacity smoothly.
5. Clock and all existing content unchanged.
6. Root and web tests pass; NSGo build passes; 1440/375/dark render fine.
7. No credentials or local paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` and `make web-build` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Verified the one-time reveal,
  absence of looping motion (identical frames 1.5 s apart), reduced-motion
  path, and 1440/375/dark rendering. Commands and results are recorded in
  PR #7. No follow-up rounds.

## CI-008 — Fit the dashboard into one viewport

- Status: Done (PR #8)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

The dashboard needs scrolling to reach projects and ingestion. Condense it
into a single desktop viewport: compact header, stat cards, executions and
right rail, then a project grid. Move project details into a right drawer.

### Scope

In: fixed-height desktop layout without page scrolling; compact execution
rows; compact rail cards; project tiles with status, rate, runs, and a
30-day strip; a click-to-open project drawer with workflows and duration
panels; a scrollable fallback for narrow windows; tests.

Out: data and API changes; removing any feature, which stays in the drawer.

### Acceptance criteria

1. At 1440x900 the page has no vertical scrolling; header, stats,
   executions, rail cards, and all projects are visible.
2. Project tiles show name, status, success rate, runs, workflow count,
   and a 30-day strip.
3. Clicking a tile opens a right drawer with the project's full card,
   including workflow duration panels; clicking the scrim or Close closes
   it.
4. Narrow windows (under 1000 px) fall back to the previous scrollable
   page.
5. Existing data, deltas, dot matrix, clock, and duration panels are
   unchanged.
6. Root and web tests pass; NSGo build passes; 1440, 375, dark render.
7. No credentials or local paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` and `make web-build` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Verified zero page scroll at
  1440x900, the project drawer and duration panel, the under-1000 px
  fallback, tests, and security. Commands and results are recorded in
  PR #8. No follow-up rounds.

## CI-009 — Move secondary data into hover tips

- Status: Done (PR #9)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

The single viewport is dense. Keep only the primary number on project
tiles and execution rows; move run counts, workflow counts, branch, PR,
and last-sync details into hover tips. The drawer keeps full details.

### Scope

In: hover tip component; slimmer project tiles; slimmer execution rows;
wider tile grid; tests; screenshots including a hovered tip.

Out: data, API, drawer content, statistics.

### Acceptance criteria

1. Project tiles show name, status, success rate, and run count; workflow
   count and last run appear in a hover tip.
2. Execution rows show title, project, duration, delta, and time; branch,
   PR, workflow, conclusion, and full time appear in a hover tip.
3. Hover tips appear on desktop and are not required on touch; the drawer
   still opens on click.
4. No page scroll at 1440x900; the grid uses wider tiles and fills more of
   the viewport.
5. Root and web tests pass; NSGo build passes; 1440/375/dark render.
6. No credentials or local paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-07 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` and `make web-build` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-07, full coverage): passed. Verified hover tips on a
  project tile, no page scroll at 1440x900, the drawer, tests, and
  security. Commands and results are recorded in PR #9. No follow-up
  rounds.

## CI-010 — Reduce the single viewport further

- Status: Rejected — superseded by the CI-011 observatory design
- Risk: Medium
- Owner: Bob
- Created: 2026-12-07

### Goal

The viewport still feels dense and the executions card overlaps the
project heading at the user's window height. Show fewer execution rows,
hide projects without a CI workflow, enlarge the remaining tiles, and make
the layout fit without overlap.

### Scope

In: three execution rows and a shorter strip; project tiles only for
projects with selected workflows, five wider columns, larger text; a hidden
count with a hover tip; main row height that fits its content; tests.

Out: data, API, drawer content, statistics.

### Acceptance criteria

1. No overlap between the executions card and the projects heading at
   1440x900 and at the user's taller window.
2. Three executions are visible; branch/PR details remain in the hover tip.
3. Only projects with a CI workflow appear as tiles; a caption reports how
   many were hidden and lists them on hover.
4. Tiles are wider (five columns), with larger name and rate text.
5. No page scroll at 1440x900.
6. Root and web tests pass; NSGo build passes; 375/dark render.
7. No credentials or local paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-08 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` and `make web-build` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-08, full coverage): passed. Verified the observatory API
  with live data, all four views and the inspector, the what-if sliders,
  filters/search/sort, playback controls, responsive layouts, tests, and
  security. Commands and results are recorded in PR #10. No follow-up
  rounds.

## CI-011 — Implement the CI observatory design

- Status: Done (PR #10)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-08

### Goal

Replace the single dashboard with the supplied four-view observatory:
Pulse (concurrency over a day and workflow lanes), Anatomy (runs/day ×
duration scatter), Audit (findings and what-if savings), and Ledger (raw
table, filters, search, sort), with a persistent inspector. Use the real
seven-day data and state sampled or inferred figures honestly.

### Scope

In: observatory API with readouts, pulse curve and lanes, repo/workflow
aggregates, platform estimates, findings, what-if levers, and ledger
entries; NSGo shell with left navigation, readouts, four views, and
inspector; filters, search, sort, sliders, timeline playback; tests.

Out: schema changes; exact platform attribution beyond job name and runner
name; queued time, artifact storage, and log traffic.

### Acceptance criteria

1. `/api/observatory?days=7` returns real readouts, a 144-point pulse, at
   least four lanes, repo and workflow aggregates, platform estimates,
   findings, three what-if levers, and ledger entries.
2. Readouts match SQL: runs/day, runner-hours/day, average and peak
   concurrency.
3. Pulse uses run intervals from stored runs; lanes use sampled runs and
   are labelled as such where sampling applies.
4. Anatomy toggles repo/workflow, places bubbles on log-log axes, and
   selecting a bubble updates the inspector.
5. Audit shows generated findings, clickable targets, three sliders that
   recompute savings, and the never-success workflow when present.
6. Ledger filters by kind, searches, sorts, and selecting a row updates the
   inspector.
7. Pulse slider and play/pause work; reduce motion is respected.
8. Root and web tests pass; NSGo build passes; 1440 and narrow render; no
   credentials or local paths.
9. README documents the observatory, sampling, and platform inference.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-08 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` and `make web-build` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-08, full coverage): passed. Verified the observatory API
  with live data, all four views and the inspector, the what-if sliders,
  filters/search/sort, playback controls, responsive layouts, tests, and
  security. Commands and results are recorded in PR #10. No follow-up
  rounds.

## CI-012 — Align NSGo controls with the observatory palette

- Status: Done (nsgo-dev/ci-status#1)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-08

### Goal

The pulse slider shows NSGo's default accent blue and a white knob, while
the rest of the page uses the phosphor dark palette. Give the app a theme
that matches the observatory so built-in controls read as one system.

### Scope

In: a custom NSGo theme derived from the default; palette roles for
background, surfaces, text, borders, accent, track, knob, field, and status
colors; forced dark appearance; slider and input styling checks.

Out: data, layout, and custom component behavior.

### Acceptance criteria

1. The pulse slider track, fill, and knob use the observatory line,
   phosphor, and ink colors; no default blue remains.
2. The ledger search field matches the dark field palette.
3. Other built-in controls show no default-theme colors.
4. Root and web tests pass; NSGo build passes; screenshots at 1600 and 375.
5. No credentials or local paths.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-08 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  - root `go build ./...` and `go test -count=1 ./...` exit 0
  - `cd web && go test -count=1 ./...` exit 0
  - `go tool nsgo build -target web` and `make web-build` exit 0
  - no database, network, token, or Node needed

### Rounds

- Round 1 (2026-12-08, full coverage): passed. Verified the themed slider
  and ledger search field, tests, NSGo build, and screenshots. Commands and
  results are recorded in nsgo-dev/ci-status#1. No follow-up rounds.

## CI-013 — Rebuild the page as the CI construction game

- Status: Done (nsgo-dev/ci-status#2, #3)
- Risk: Medium
- Owner: Bob
- Created: 2026-12-08

### Goal

Replace the four-view observatory with the supplied single-screen
construction-game design, driven by live GitHub Actions data and NSGo only.

### Scope

In: game aggregate in `GET /api/observatory` (repository level, streak, last
14 conclusions, workflows, running/queued counts, BUG boss, daily quests,
today stats, combo, 7×24 heat grid); NSGo layout with top bar, repository
list, canvas city, live run log, focus card, daily quests, collapsible panels,
and hidden-HUD mode; GitHub dark palette with the design's eight accent
colours; tests, README, and task record.

Out: schema migrations, ingestion changes, new API endpoints, deployments,
or changes to the existing analytics aggregates.

### Acceptance criteria

1. `go build ./...`, `go test -count=1 ./...`, `cd web && go test ./...`, and
   `go tool nsgo build -target web` exit 0.
2. The page shows live org level/XP/combo, per-repository level, streak, and
   14-segment health bars; clicking a row or building opens the detail card.
3. A default-branch failure produces a BUG boss; no failure produces the
   peace banner. Running repositories show a worker; failures show fire.
4. The 7-day heat grid, task log, daily quests, and today statistics render
   from the API block, not simulated data.
5. Layout holds at 1440×920, 1100×780, and 800×720 without page scrolling.
6. No credentials, local paths, or business data in the diff.

### Environment

- Eva status: Environment Ready
- Eva evidence: existing admission for this repository on 2026-12-08
  (Go 1.27.4, NSGo v0.5.0); root and web builds pass.

### Rounds

- Round 1 (2026-12-08, full coverage): passed self-test. `go build ./...`,
  `go test -count=1 ./...`, `cd web && go test -count=1 ./...`, `make check`,
  and `go tool nsgo build -target web` exit 0. Live API on a local server
  returns the game block; screenshots at 1440×920, 1100×780, and 800×720
  show no page scrolling; CDP click on the canvas opens the repository
  detail card.

- Round 2 (2026-12-08): a long run title pushed the duration and age into
  the middle log column. Constrain and clip both log rows; `make check`
  exits 0 and the 1440×920 screenshot shows the ellipsis before the time
  column.

## CI-014 — Match the construction game to the supplied design

- Status: In Review
- Risk: Medium
- Owner: Bob
- Created: 2026-12-08

### Goal

Make the single-screen construction game match the supplied design export at
1440×920: the same geometry, copy, colours, interactions, motion and isometric
city, with every figure computed from live GitHub Actions data.

### Scope

In: layout and copy of the top bar, repository list, run log, bottom cards,
legend, focus card, collapsed panels and the hidden HUD; JST clock; the
design's numeric rules; toasts raised by snapshot changes; panel state in
localStorage; API fields for run numbers, actors, in-progress runs, XP, coins
and boss state; an isometric city drawn from the design's scene model and
camera; motion and effects from the design's CSS and scene script.

Out: copying the design's three.js or React code and font files; WebGL; an
NSGo upgrade (v0.5.0 stays); new Go dependencies; database migrations;
workflow changes; sync or ingestion changes; the design's simulated data
generator and its editor-only simSpeed prop.

Delivery: M1 (layout, copy, data and behaviour) and M2 (the static
isometric city) ship together, because the first review showed the city was
still a placeholder. M3 (motion and effects) follows in its own pull
request.

### Decisions

- D1: all three milestones.
- D2: responsive rules follow the design's media queries (900 px and below
  stacked and scrolling; 901–1180 px adjusted). This supersedes the 800×720
  no-scroll requirement in CI-013 item 5.
- D3: the clock label reads `JST · 实时数据`; the design shows `JST · 模拟数据`.
- D4: system font fallback; no bundled fonts.
- D5: uncommitted work in the `design-fidelity` worktree stays untouched.
- D6: numeric rules follow the design: organisation level
  `floor(sqrt(XP/60)) + 1` with four rank names; per-success XP and coins;
  health and duration windows.

### Acceptance criteria

Geometry (1440×920, Chrome DevTools measurement, tolerance ±2 px)

1. Organisation card at (20,16), 318×97; clock card at (1152,16), 268×107;
   title block spans x 350–1140.
2. Middle row starts at y 135 with height 605; left panel (20,135) 302×471;
   right panel (1068,135) 352×488; centre column (336,135) 718×605.
3. Repository rows are 48 px high from y 185; the first run row is 52 px and
   the others 55 px.
4. Bottom row at y 752, height 150; cards 592, 257, 257 and 257 px wide at
   x about 20, 624, 893 and 1163.
5. No vertical scrolling at 1440×920. A selected repository opens a focus
   card 540 px wide, centred at the bottom of the centre column, with a 3 px
   top border in the repository colour.

Copy

6. Every visible string of the design template appears verbatim in the
   matching state. Number formats match, for example `2m 12s` and `95.0%`.
   The only exception is D3.

Colour

7. Panel background `rgba(13,17,23,.92)`, border `#30363D`, radius 14,
   shadow, status colours `#3FB950`, `#D29922` and `#F85149`, the eight
   accent colours and the text colours match the design's computed styles.

Behaviour

8. A click on a row or a building opens the focus card; a second click or the
   close control closes it. The left, right and bottom panels and the HUD
   collapse and expand. Panel state survives a reload through the
   localStorage key `ci-site-panels`.
9. Toasts show at most four queued items, each for 3.4 seconds. Snapshot
   changes raise them; the first load does not.
10. Keyboard focus ring `#D29922`; row and button hover as in the design CSS.

Numbers (Go unit tests)

11. Repository level `min(6, 1 + floor(ok / 12))`. Organisation level and
    rank follow D6. XP progress is `(XP − lo) / (hi − lo)` with
    `lo = (L − 1)² × 60` and `hi = L² × 60`.
12. The health bar shows the last 14 completed results. A repository is
    failing when any workflow's latest completed result failed.
13. Each success adds XP `12 + min(streak including this run, 10)`, plus 40
    for fixing a failed workflow and 60 for ending a boss.
14. Each success adds coins `3 + floor(min(combo, 30) / 3)`; each completed
    quest adds its reward.
15. Boss HP is 100 unless a fix run is in progress; then it falls with that
    run's progress.

City (M2)

16. One orthographic camera: azimuth 45°, elevation 0.6 rad, fitted to the
    centre column. The island's projected corners match values computed from
    the design's parameters within 3 px.
17. Static checklist against the design screenshot: tiles, HQ, floors,
    windows, flags, lamps, trees, roads, fences, cranes, fire, smoke, boss,
    labels and health bars.

Motion (M3)

18. Animations use the design's CSS durations: pulse 1.2 s, spin 1 s, pop
    0.5 s, rise 0.35 s, hot 1.6 s. Reduced motion stops the loops.
19. At 1440×920 with the HUD visible, the city canvas averages at least 30
    fps over 5 seconds. Animation pauses while the page is hidden.

Engineering

20. `make check` exits 0. `gofmt -l .` and `go vet ./...` print nothing in
    both modules. `go.mod` and `go.sum` are unchanged; no migration or
    workflow file changes.
21. Live data: `docker compose up -d`, `make migrate`, `make sync-demo` with
    `GITHUB_TOKEN` from `gh auth token`. API figures match database queries.
22. No tokens, connection strings or local absolute paths in the diff,
    commits or pull request text.

### Environment

- Eva status: Environment Ready
- Eva evidence: 2026-12-08 on darwin/arm64 with Go 1.27.4 and NSGo v0.5.0.
  Root `go build ./...`, `go test -count=1 ./...`, `go vet ./...`,
  `gofmt -l .` and `make web-build` exit 0. In `web`, `go build ./...`,
  `go test -count=1 ./...` and `go vet ./...` exit 0. Docker is running.
  The repository has no CI workflow, so Testing evidence is local command
  output.

### Rounds

- Round 1 (2026-12-08): full acceptance. `make check`, `gofmt -l` and
  `go vet` in both modules; 1440×920 geometry dump within ±1 px; 1024×900
  and 800×900 screenshots; row, canvas, close, collapse, hide and show
  actions; toast queue; localStorage persistence; live API against the
  local database. Passed.
- Round 2 (2026-12-08, M3): `make check`, `gofmt -l` and `go vet` pass in
  both modules. At 1440×920 with the GPU the scene redraws 30.9 times a
  second over 7 s; a screencast of the page measures 35.4 fps. With the
  page hidden the canvas is unchanged over 1.8 s and resumes when shown.
  With reduced motion the canvas is unchanged over 2 s and the HUD loops
  stop. A fresh completion raises the level-up toast and the `LEVEL UP`
  and `+XP` float text. Pulse uses 1.2 s, spin 1 s, pop 0.5 s and hot
  1.6 s. Rise is not applied: NSGo v0.5.0 has no translate keyframe below
  a quarter of the view's height, so the focus card appears at rest. CI-015
  replaces this once NSGo custom keyframes are available.

### Milestones

- M1 layout, copy, data and behaviour: implemented; in review.
- M2 isometric city: implemented; in review.
- M3 motion and effects: implemented; in review.

## CI-015 — Adopt NSGo custom keyframes

- Status: In Progress
- Risk: Medium
- Owner: Bob
- Created: 2026-12-09

### Goal

Replace the entry-motion approximations with the design's keyframes after
NSGo PR #3480 (custom keyframe stops) merged.

### Scope

In: the NSGo dependency in `web/go.mod` and `web/go.sum`, the focus card and
toast animations in `web/game.go`, and this record.

Out: API, store, migrations, workflows, and the rest of the design's motion.

### Acceptance criteria

1. `web/go.mod` requires an NSGo pseudo-version at or after `9c73512`, which
   contains #3480; `go.mod` and `go.sum` update together.
2. The focus card uses a 350 ms custom keyframe: opacity 0 → 1 and
   `TranslateY` 0.035, about 10 px on the card.
3. The toast uses a 500 ms custom keyframe with opacity, scale 0.94 → 1.02
   → 1 and a small vertical move.
4. On the web build, sampling the card's computed opacity and top shows the
   350 ms ramp and the 10 px rise; the toast scales in.
5. Reduced motion disables both; the 30 fps scene and the 1440×920 geometry
   are unchanged.
6. `make check`, `gofmt -l` and `go vet` pass in both modules; no API,
   migration or workflow change.
7. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014; Go 1.27.4 builds and
  tests the merged NSGo pseudo-version on darwin/arm64.

### Rounds

- Not started.

### Milestones

- Dependency bump and exact entry motion: implemented; in review.

## CI-016 — Keep the clock actions inside the card

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

Keep the "在 GitHub 打开 <org>" link and the hide button inside the clock
card when the system font is wider than the design's.

### Scope

In: the clock card's action row in `web/game.go` and this record.

Out: API, data, and the other panels.

### Acceptance criteria

1. At 1440×920 and 1152×640 the link's box starts at or right of the card's
   content left, ends left of the button, and the button ends inside the
   card's content right. The full organisation name shows, with no ellipsis.
2. The clock card stays 268×107 at 1440; the actions stay on one line and
   nothing is clipped.
3. `make check`, `gofmt -l` and `go vet` pass in both modules.
4. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Clock action row: implemented; in review.

## CI-017 — Turn the city freely

- Status: In Progress
- Risk: Medium
- Owner: Bob
- Created: 2026-12-09

### Goal

Let the main city turn with a horizontal drag instead of a fixed camera
angle. The box faces, windows, doors, fences, labels and hit areas follow
the view.

### Scope

In: the pan wrapper around the city canvas, the rotation signal, the scene
projection, face selection and depth order in `web/game.go` and
`web/scene.go`, tests, and this record.

Out: API, data, the other panels, and pinch zoom.

### Acceptance criteria

1. A horizontal drag turns the city continuously in either direction past
   ±180°. The angle holds after release, and a fling coasts to rest.
2. The visible box faces, windows, doors, fences and cones follow the
   camera at 45°, 135°, 225° and 315°; nearer sites draw over farther ones.
3. A press without a drag still opens the focus card; a drag does not.
4. At 800×900 a horizontal drag over the city turns it without moving the
   page scroll; a vertical drag stays with the page.
5. Focus mode keeps the selected site centered and clipped to the centre
   column at any angle.
6. Reduced motion removes the fling; the direct drag still works.
7. `make check`, `gofmt -l` and `go vet` pass in both modules; the 1440×920
   geometry and the 30 fps scene are unchanged.
8. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Free city rotation: implemented; in review.

## CI-018 — Fold the boss banner

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

Let the boss alert fold into a compact pill so it stops occupying the top
centre, and remember the choice.

### Scope

In: the boss banner and pill in `web/game.go`, the panel state in
`web/panels.go`, tests, and this record.

Out: data, API, and the other panels.

### Acceptance criteria

1. Pressing the boss banner folds it into a compact pill with the boss name
   and HP; pressing the pill restores the banner.
2. The choice persists in `ci-site-panels` under `boss` across reloads;
   older stored values without the key open the banner.
3. The expanded banner and folded pill stay within 380 px at 1440, 1024 and
   800 widths; the 1440×920 geometry is unchanged.
4. Hiding the HUD hides both; the boss stays visible in the left row badge
   and on the city.
5. `make check`, `gofmt -l` and `go vet` pass in both modules; no API
   change.
6. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Foldable boss banner: implemented; in review.

## CI-019 — Match the boss bug to the design

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

Replace the screen-space boss with the design's model and motion: a red
shell with a seam and five spots, a dark head with eyes and antennae, six
walking legs, a 2.4-unit orbit that faces its travel, the design's bob and
a short grow-in.

### Scope

In: `drawBoss`, the boss pose and scale, the boss beam and tag anchor in
`web/scene.go`, tests, and this record.

Out: boss data, the banner, the API and the other scene objects.

### Acceptance criteria

1. The bug orbits its site at 2.4 units, 0.42 rad/s, faces the direction
   of travel and bobs on the design's seven-cycle rhythm.
2. The shell is red with a dark seam and five spots; the head carries two
   eyes and two antennae; six two-segment legs step with the design's
   twelve-cycle phase.
3. The bug draws before or after its building by camera depth; the boss tag
   sits above the bug and follows it.
4. A new boss grows from 0.01 to 1.15 in 0.6 s.
5. The scene, tags and HUD keep their 1440×920 geometry; `make check`,
   `gofmt -l` and `go vet` pass; no API change.
6. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Design boss bug: implemented; in review.

## CI-020 — Spin the city in on entry

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

On the first snapshot, turn the city one full turn from the design angle,
fast to slow, and settle at 45° as the entrance animation.

### Scope

In: the first-snapshot hook, the rotation tick and the intro easing in
`web/game.go`, a test, and this record.

Out: the scene drawing, the HUD, the API and the drag rotation.

### Acceptance criteria

1. The first snapshot starts a 2.6 s entrance from one full turn back to
   the design angle, easing out to rest.
2. The entrance runs once per load; later snapshots do not restart it, and
   a drag cancels it.
3. Reduced motion shows the city at rest without the entrance.
4. The city ends at the 45° design angle; the 1440×920 geometry is
   unchanged.
5. `make check`, `gofmt -l` and `go vet` pass in both modules; no API
   change.
6. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Entrance spin: implemented; in review.

## CI-021 — Prepare the repository for open source

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

Publish the repository under the same Apache License 2.0 as NSGo, with the
documents a contributor and a security reporter need.

### Scope

In: `LICENSE`, `NOTICE`, README license and contribution sections,
`CONTRIBUTING.md`, `SECURITY.md`, `.editorconfig` and the GitHub issue and
pull request templates.

Out: module paths, CI workflows, repository visibility, and code behavior.

### Acceptance criteria

1. `LICENSE` is the Apache License 2.0 with the NSGo copyright, and GitHub
   detects it as Apache-2.0.
2. `NOTICE` names NSGo and its license; the README links the license,
   contributing and security documents.
3. A new contributor can set up, run the checks and open a pull request from
   `CONTRIBUTING.md` without internal context.
4. `SECURITY.md` sends reports to GitHub's private advisory form.
5. No code, module path, workflow, secret or machine-specific path changes;
   `git diff --check` passes.
6. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014; this task changes
  documents only.

### Rounds

- Not started.

### Milestones

- License and community files: implemented; in review.

## CI-022 — Credit nsgo-dev and show the demo

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

Make the project copyright read nsgo-dev and show a recorded demo on the
README.

### Scope

In: the copyright line in `LICENSE` and `NOTICE`, `docs/showcase.gif`, the
README image and license line, and this record.

Out: code, the NSGo attribution, and the source video.

### Acceptance criteria

1. The project copyright line reads `nsgo-dev`; NSGo keeps its own ONEO
   attribution.
2. The README shows `docs/showcase.gif`; the GIF is 1100×603, 14 s and at
   most 8 MB; the source `.mov` is not committed.
3. No code, API or workflow changes; `make check` and `git diff --check`
   pass.
4. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014; this task changes
  documents and one image.

### Rounds

- Not started.

### Milestones

- Copyright and showcase GIF: implemented; in review.

## CI-023 — Make GitHub recognise the Apache-2.0 license

- Status: In Progress
- Risk: Low
- Owner: Bob
- Created: 2026-12-09

### Goal

Make GitHub report the repository license as Apache-2.0.

### Scope

In: `LICENSE` and this record.

Out: the license choice, the copyright holder, `NOTICE`, the README and all
code.

### Acceptance criteria

1. `LICENSE` is the canonical Apache License 2.0 text with the nsgo-dev
   copyright; GitHub and licensee report Apache-2.0.
2. The copyright holder stays nsgo-dev; `NOTICE` keeps the NSGo attribution
   unchanged.
3. No code, API, workflow or document changes beyond `LICENSE` and the task
   record; `git diff --check` and `make check` pass.
4. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014; this task changes
  one document.

### Rounds

- Not started.

### Milestones

- Canonical license text: implemented; in review.

## CI-024 — Move the module path to nsgo-dev

- Status: In Progress
- Risk: Medium
- Owner: Bob
- Created: 2026-12-09

### Goal

Move both Go modules and the NSGo app id from the personal namespace to
nsgo-dev before the repository is published.

### Scope

In: the module lines in `go.mod` and `web/go.mod`, every import of the old
path, the `web/nsgo.yaml` app id, and this record.

Out: code behavior, dependencies, the API, the build output layout and the
HTTP routes.

### Acceptance criteria

1. The root module is `github.com/nsgo-dev/ci-status` and the web module is
   `github.com/nsgo-dev/ci-status/web`; no `laotree` reference remains.
2. The NSGo app id reads `dev.nsgo.cistatus`.
3. `make check`, `gofmt -l` and `go vet` pass in both modules, and a built
   site loads against the mock API with the usual 1440×920 layout.
4. No dependency, API, route or storage-key change; `git diff --check`
   passes.
5. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Module path and app id: implemented; in review.

## CI-025 — Run the checks in GitHub Actions

- Status: In Progress
- Risk: High
- Owner: Bob, Con
- Created: 2026-12-09

### Goal

Gate every pull request and every push to the default branch on the same
checks a contributor runs locally.

### Scope

In: `.github/workflows/check.yml`, the CI paragraph in `CONTRIBUTING.md`,
and this record.

Out: branch protection, the checks themselves, secrets, deployment and
release automation.

### Acceptance criteria

1. The workflow runs on pull requests and pushes to `master`; draft pull
   requests wait until they are ready for review.
2. The job has read-only repository permissions and pins both third-party
   actions to a full commit SHA.
3. Each run checks formatting on tracked Go files, vets both modules and
   runs `make check`; no secret is required.
4. The pull request run is green, and `CONTRIBUTING.md` describes the CI
   check.
5. `git diff --check` passes; no tokens, connection strings or local
   absolute paths in the diff, commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.
- The user confirmed the High risk for this workflow in the task plan.

### Rounds

- Not started.

### Milestones

- Check workflow: merged; verified green on `master`.

## CI-026 — Count only decided runs in the repo success rate

- Status: In Progress
- Risk: Medium
- Owner: Bob
- Created: 2026-12-09

### Goal

Make the per-repository success rate agree with the metrics ledger and stop
showing a false 0% when recent runs were cancelled.

### Scope

In: `gameRate`, the `decided` field on `GameRepo`, the focus card rate and
tint, tests, and this record. Out: the 14-run window, the org-level rate,
the metrics API, storage, and the sync.

### Acceptance criteria

1. `gameRate` divides by success plus failure and ignores cancelled,
   skipped, neutral and stale runs.
2. A repository with no decided run in its recent history shows `—` and a
   neutral tint, not `0%` red.
3. A repository with mixed decided runs shows the correct share, for
   example aether-game shows 100% for two successes and twelve cancelled
   runs.
4. The org-level success rate, the metrics ledger, the 14-run history bars
   and the HUD geometry are unchanged.
5. `make check`, `gofmt -l` and `go vet` pass in both modules; the built
   site shows the corrected cards against a fixture with cancelled runs.
6. No tokens, connection strings or local absolute paths in the diff,
   commits or pull request text.

### Environment

- Eva status: Environment Ready, inherited from CI-014.

### Rounds

- Not started.

### Milestones

- Decided-run rate and dash state: implemented; in review.
