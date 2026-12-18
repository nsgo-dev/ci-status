# Changelog fragments

Each pull request with a user-visible change adds one kebab-case Markdown file here, such as `keep-boss-after-rerun.md`, instead of editing `CHANGELOG.md`.

```markdown
### Fixed

- Keep the BUG boss while a failed run is re-run. (#12 by @alice)
```

- Use only the Keep a Changelog headings `### Added`, `### Changed`, `### Deprecated`, `### Removed`, `### Fixed` and `### Security`.
- Write one short sentence per bullet, at most 120 characters before the references, describing what a user notices.
- Credit each pull request's author, and leave out refactors, tests, CI, tooling and docs.
- Group related pull requests into one fragment and one bullet.

A release rewrites `CHANGELOG.md` from these fragments and deletes them.
