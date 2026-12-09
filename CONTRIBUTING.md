# Contributing

ci-status is an NSGo app: a Go server that ingests GitHub Actions runs into
PostgreSQL and a Go-to-WebAssembly frontend that renders the construction
game. Contributions are welcome under the Apache License 2.0.

## Development

Prerequisites: Go 1.27.4 or newer and Docker (OrbStack or Docker Desktop).
No Node installation is needed; the first web build downloads the pinned
NSGo module.

```sh
cp .env.example .env
# Set POSTGRES_PASSWORD in .env and the matching password in DATABASE_URL.
docker compose up -d
make migrate
GITHUB_TOKEN=$(gh auth token) make sync-demo
make dev
```

Open http://localhost:8099. `make dev` builds the web app and serves it from
the Go server.

## Checks

```sh
make build
make test
make web-build
make web-test
```

`make test` and `make web-test` need no database, network or token. Before
opening a pull request, also run:

```sh
gofmt -l .
go vet ./...
```

in both the root module and `web`. CI runs formatting, vet and `make check` on
every pull request; include the real commands and their output in the pull
request's Testing section as well.

## Pull requests

- Open one change per pull request from a feature branch; do not mix
  unrelated files, formatting or refactors.
- Add or update tests for behavior changes, and keep the existing checks
  green.
- Describe what changed, why, how it was tested, the risk and the rollback.
- Never commit `.env`, tokens, connection strings, customer data, real logs
  or machine-specific absolute paths.
- Keep user-visible copy in Simplified Chinese and code comments in
  Simplified Technical English.

## Reporting security issues

Do not open a public issue for a vulnerability. Follow
[SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contribution is licensed under the
[Apache License 2.0](LICENSE), without additional terms.
