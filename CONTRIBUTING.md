# Contributing

Contributions are welcome under the Apache License 2.0. Set up and run the project as described in the [README](README.md#run-locally), and read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code.

## Checks

Run the commands in [README Development](README.md#development), then these in both the root module and `web`:

```sh
gofmt -l .
go vet ./...
```

CI runs formatting, vet and `make check` on every pull request. Include the real commands and their output in the pull request's Testing section.

## Pull requests

- Open one change per pull request from a feature branch; do not mix unrelated files, formatting or refactors.
- Add or update tests for behavior changes, and keep the existing checks green.
- Describe what changed, why, how it was tested, the risk and the rollback.
- Add a [changelog fragment](changelog.d/README.md) for a user-visible change.
- Never commit `.env`, tokens, connection strings, customer data, real logs or machine-specific absolute paths.
- Keep user-visible copy in Simplified Chinese and code comments in Simplified Technical English.

## Reporting security issues

Do not open a public issue for a vulnerability. Follow [SECURITY.md](SECURITY.md).

## License

By contributing, you agree that your contribution is licensed under the [Apache License 2.0](LICENSE), without additional terms.
