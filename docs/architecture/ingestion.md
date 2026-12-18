# Ingestion

Ingestion keeps PostgreSQL close to GitHub's view of one organization's public CI runs while spending few API requests. It runs from the server's scheduler every `SYNC_INTERVAL` and from `cmd/sync` on demand.

## Discovery and repository identity

Every tick discovers the configured org and keys each project by GitHub's repository id, so a rename keeps one project and its runs.

Everything stored is served publicly, so a project that is no longer public is deleted with its runs, jobs and sync rows. That covers private, deleted, hidden and blocked repositories, such as a DMCA takedown (`451`) or a disabled repository (`403 Repository access blocked`). The same check runs when the daily repository read finds a project changed.

GitHub answers the old name of a renamed or transferred repository with the repository under its new name. A stored name that now answers with another repository id, or another owner, is deleted the same way.

A new repository may take the name of a stored project with another id. It starts as a new project, and the old one is moved aside. On its next discovery or sync, the moved-aside project is looked up by repository id, then renamed or deleted. None of its runs are read under the moved-aside name.

## Scheduling

Each tick syncs a bounded set of enabled projects, least recently synced first:

- Synced projects keep their `SYNC_PROJECT_LIMIT` round-robin slots.
- Never-synced projects get up to three times that many extra slots, plus unused round-robin slots, so a new repository is synced in the tick it appears.
- A first sync in the scheduler reads runs only and leaves job samples to the next sync, which keeps the burst cheap.
- A rate-limited sync keeps its place in the queue, and no request is sent until GitHub's `Retry-After` or rate-limit reset has passed.
- A PostgreSQL advisory lock per project keeps the server and the CLI from syncing the same project at once.

## Workflow selection

The repository's default branch and workflows are read once per day. CI workflows are selected by file name (`ci.yml`, `test.yml`, `tests.yml`, `check.yml`, `build.yml`, `lint.yml`) or by a word in their name (`ci`, `test`, `tests`, `check`, `build`, `lint`, `verify`).

Only selected workflows are read or shown. Workflow-scoped paging keeps the newest 1,000 runs of each CI workflow instead of sharing that limit with triage and deployment workflows.

The selection lives in `project_workflows.selected`. A selection changed there by hand survives later reads, unless GitHub no longer lists the workflow.

## Paging and the watermark

Each selected workflow is read through its own runs endpoint, with its own ETag and watermark, least recently synced first. Paging stops at a short page, at the watermark, at the newest 1,000 runs, or at the page budget shared by the project's workflows. A `304 Not Modified` costs no budget.

GitHub lists only about the newest 1,000 runs, and nothing older is backfilled. A sync that fails or runs out of budget keeps the pages it finished and records where it stopped. The watermark advances only once the listing has been read down to it.

The next attempt resumes one page above the first unread page, so runs pulled up by deleted newer runs are not skipped. That extra page is free when a page of budget is left for the first unread one.

Each attempt is recorded in `sync_runs`, and the workflow's `last_synced_at` advances even on failure, so one bad project cannot starve the others. GitHub API errors, rate-limit pauses and timeouts are stored as they are. Any other error is stored as `internal error`, because `/api/syncs` serves it publicly, and the full error goes to the log.

## Unfinished runs and re-runs

Runs stored as queued or running are re-read after newer runs push them past the pages a sync reads, so they get their final status. A stored unfinished run GitHub no longer has is dropped.

A run may be first seen on a later attempt, or skip attempts between two syncs. The unseen attempts then finished unread, so their results are fetched from GitHub's run attempt endpoint and kept in attempt order. Only a few are read per sync, most recently re-run first, and only for attempts started within the last seven days. The [game](observatory.md#game) depends on these results to keep the boss honest across re-runs.

## Job samples

Jobs are sampled so the page can show a run's parts without one request per run. Each workflow contributes the two newest runs per day over 14 days, failed runs, and runs longer than twice its median, capped by `JOBS_PER_PROJECT` per sync.

- A run's jobs are read once it has completed, so they are final. A re-run is read again however old the run is.
- A sampled run GitHub no longer has is dropped with its run row.
- Once its jobs are stored, a run's start and duration come from its first job start. This leaves out runner wait time, which GitHub's `run_started_at` includes. Sampling unusually long runs keeps a long wait from passing as a slow build.

Step-level timings and every run's jobs are out of scope on purpose.
