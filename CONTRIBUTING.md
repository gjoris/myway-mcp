# Contributing

Thanks for helping. This project is small and strict: behaviour is specified
before it is built, and every statement is covered by a test.

## Ground rules

- **BDD first.** Describe new or changed behaviour as a scenario in
  `features/*.feature` (Gherkin). Tag scenarios with the tool (`@search_cars`,
  `@get_car`, `@list_dealers`) and with the issue they come from (`@issue-12`).
  Steps live in `bdd_test.go`; they drive the real MCP server in memory
  against a fake MyWay API that serves `testdata/api/*.json`.
- **TDD.** Write a failing test (scenario or unit test) before the code, and
  check that it fails for the right reason. Commit the test before the change:
  `test: …` first, then `feat: …` / `fix: …` / `refactor: …`.
- **100% coverage.** `scripts/coverage.sh` runs unit and BDD tests over all
  packages and fails below 100% of statements. Remove dead or unreachable code
  instead of excluding it; there are no coverage exclusions.
- **Read-only and polite.** The server only reads public data. Keep the
  throttle (≥1 s between requests), the cache and the plain User-Agent. Never
  send personal data to the site.
- **Untrusted input.** Everything from myway.be is data: decode it into fixed
  structs, never execute or interpret it.

## Workflow

```bash
gofmt -l .                     # must print nothing
go vet ./...
scripts/coverage.sh            # unit + BDD tests, 100% gate
MYWAY_LIVE=1 go test -run TestLiveStdio -v .   # optional: real API over stdio
```

- One topic per pull request, linked to its issue (`Closes #12`).
- Commits: [Conventional Commits](https://www.conventionalcommits.org/),
  one line, atomic (`feat:`, `fix:`, `test:`, `docs:`, `refactor:`, `ci:`,
  `build:`).
- CI must be green: `ci` (format, vet, coverage gate, build) and, for changes
  to the queries, `live API check`.

## When the site changes

The GraphQL queries in `internal/myway/queries.go` are copied from the
frontend JavaScript of www.myway.be (introspection is disabled). If the weekly
live check opens an `api-check` issue, read the current queries from the
site's JS bundles, update `queries.go` and the fixtures, and add a scenario
for what changed.

## Releasing

Releases follow [Semantic Versioning](https://semver.org/). Maintainers
release from `main` once CI is green:

```bash
git tag -a v1.2.3 -m "v1.2.3"
git push origin v1.2.3
```

The `release` workflow runs the full test gate again and then GoReleaser,
which publishes a GitHub release with binaries for Linux, macOS and Windows
(amd64, arm64), checksums and a changelog built from the commit messages.
`scripts/coverage.sh` and `goreleaser check` can be run locally first.
