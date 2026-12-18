# Observatory and game

The API turns stored runs into the figures the page shows. The server computes all of them, so the web app stays a renderer and every figure has one definition.

## API

| Endpoint | Purpose |
| --- | --- |
| `GET /api/healthz` | Database liveness |
| `GET /api/status?days=1` | Overall banner, window totals, sync freshness and ingestion health |
| `GET /api/projects?days=1` | Per-project window stats, 30-day buckets, CI workflows and job durations |
| `GET /api/projects/{id}/metrics?days=30` | Daily buckets and stats for one project |
| `GET /api/projects/{id}/runs` | Recent runs for one project |
| `GET /api/runs` | Latest runs across projects |
| `GET /api/syncs` | Pull telemetry |
| `GET /api/observatory?days=7` | Observatory figures and the `game` block the page draws |
| `GET /robots.txt`, `GET /sitemap.xml` | Crawler rules and the page's canonical URL |

Ingestion counts as healthy when the newest project pass started within three `SYNC_INTERVAL` ticks (at least 15 minutes), and fewer than half of the recent passes failed. Passes of repositories without selected workflows call no GitHub endpoint and are not counted. One repository GitHub keeps refusing therefore does not mark ingestion unhealthy.

## Observatory figures

The window is seven days, and every figure counts only the repositories of `DEMO_ORG`.

- Readouts are runs and runner-hours per day, and the 24-hour average and peak concurrency.
- Concurrency comes from the start and end of stored runs. Runs still in progress count up to now, except in archived or disabled repositories, which are no longer synced.
- Anatomy and the ledger aggregate completed runs by repository and workflow.
- Findings name the top consumer, never-successful workflows, duration regressions, the cancellation share and peak-to-average concurrency. Share findings fire only well above an even split across workflows.
- Platforms come from job and runner names, defaulting to Linux. Their shares are of sampled job time, and sampled figures are labeled as such.

## Game

The `game` block is the page's view of the same window: per-repository level, streak, recent conclusions, running and queued counts, quests, the best combo and a 7×24 heat grid.

A repository's BUG boss is its latest default-branch failure that no success of the same or a newer run has fixed. The rules keep the boss honest:

- Pull request runs never count, even from a branch named like the default branch.
- A workflow that has not failed again for seven days stops counting.
- A re-run keeps the results of every attempt it replaced, so re-running a failed run keeps the boss while it runs and kills it when it passes.
- Archived and disabled repositories never count as running.

The peace banner starts at the last time a boss was killed, cleared or expired.

## Page

The page is one full-screen construction site: an isometric building per repository, workers on running sites and fire on failed ones. Its panels list repositories, stream recent runs and show daily quests.

The page's description, share image and canonical URL come from `web` in `web/nsgo.yaml`. `robots.txt` and `sitemap.xml` read the site URL from the canonical link `nsgo build` writes into `index.html`. A deployment on another domain therefore changes `web.url` alone, and without it the sitemap is not served.

The web build is about 30 MB, mostly WebAssembly, and the browser downloads it once. NSGo's web target is an app platform rather than a static site generator, which fits a single-page dashboard.
