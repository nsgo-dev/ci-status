# Review focus

This repository reads public GitHub data and stores it locally. Review the
following in addition to the shared checklist.

- GitHub token handling: the token comes from the environment; it must never
  be logged, stored, or written into the repository.
- SQL: every query is parameterized. Migration files only create schema.
- Sync budgets: page, project, and time limits must be enforced; a sync must
  never block API reads.
- GitHub input is untrusted: validate response sizes, handle 403/429, and do
  not build shell commands or filesystem paths from it.
- Frontend renders API data through React escaping; do not inject raw HTML.
