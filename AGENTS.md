# ci-status

A CI observatory that pulls one GitHub organization's Actions runs into PostgreSQL and shows them as an NSGo construction game. Read [ARCHITECTURE.md](ARCHITECTURE.md) before coding, then the relevant subjects.

## Principles

- Store and serve only public repositories. Treat every stored row as public.
- Never log, store or commit the GitHub token, database passwords or connection strings.
- Keep every figure in the server. The web app renders the API and computes nothing of its own.
- Keep sync budgets enforced. A sync must never block API reads or starve other projects.
- Write user-visible copy in Simplified Chinese and code comments in Simplified Technical English.

## Working with the user

- Commit, push and open pull requests only when asked.
- Merge into `master` only when the user asks. Every push to `master` publishes an image that the public instance deploys.

## Verification

Run the commands in [README Development](README.md#development), plus `gofmt -l .` and `go vet ./...` in both the root module and `web`. Check visible changes in the browser with `make dev`.

## Documentation

- Update a document only when a fact its reader needs changes.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries and reasons, not names, fields, defaults or step-by-step behavior.
- Keep each document within its budget; check its size after editing it and trim it before handing off when it is over.
- Record user-visible outcomes as one-sentence bullets (≤120 characters, no internals) crediting each pull request's author, such as `(#12 by @alice)`. Put them in a kebab-case fragment under `changelog.d/`, never directly in `CHANGELOG.md`; see [changelog.d/README.md](changelog.d/README.md).
- Do not keep roadmap or task files in the repository; track planned work in GitHub Issues.
- Repair documents you touch instead of only appending to them.
- Keep `README.md` and `docs/readme/README.zh-CN.md` equivalent; everything else is English.
- Keep documentation on the code branch and reconcile it during merges.
