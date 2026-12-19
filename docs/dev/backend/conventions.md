# Conventions: commands, coding rules, testing

# Backend — Plantry

Go binary (module `github.com/jaltszeimer/plantry/backend`). Must cross-compile to ARM with no CGO — use `modernc.org/sqlite` (pure Go), never `mattn/go-sqlite3`.

## Commands

All commands run from `backend/`:

```bash
go build ./...                        # compile
go test ./...                         # all packages: CI and scripts/check.sh run it; the command-guard hook blocks it by hand
go test -run TestName ./path/...      # single test
go vet ./...                          # vet
golangci-lint run                     # lint
sqlc generate                         # regenerate from queries + schema
go test ./pkg -run TestName           # the edit loop: no race, test cache on (never -count=1)
scripts/check-sqlc-usage.sh           # every sqlc query needs a non-test caller
go tool deadcode -test ./...          # unreachable functions (pinned x/tools); the check ignores sqlcgen/
go run ./cmd/plantry backup -out F    # consistent copy of the database + secret.key (see Backup in `operations.md`)
```

`go tool deadcode -test ./...` must report nothing outside `internal/adapters/sqlite/sqlcgen/`; `scripts/check.sh --full` and CI run it, with the tool version pinned in `go.mod`. Remove the dead function instead of keeping it. Both also cross-build `GOOS=linux GOARCH=arm64` and `GOARCH=arm GOARM=7` (`CGO_ENABLED=0`), so a CGO or arch-specific dependency fails there.

The race detector (`go test -race -short -gcflags=modernc.org/sqlite/...=-race=false ./...`) runs in CI, and in the repo-root `scripts/check.sh --full` when the branch touches concurrency; see `docs/dev/testing.md`. **Test databases** come from `testhelper.NewTestDB` (a copy of a migrated template), `NewTestDBFrom(t, testhelper.SnapshotDB(t, db))` for a fixture built once per process, or `DSN`/`DSNWith` for a test that opens its own file: they turn fsync off. A test that is slow by nature calls `testhelper.Slow(t, reason)`.

`scripts/check-sqlc-usage.sh` fails when a `-- name: X` in `internal/adapters/sqlite/queries/*.sql` has no `.X(` in a non-test `.go` file outside `sqlcgen/`. It runs in CI and in the repo-root `scripts/check.sh --full`; delete the query instead of keeping it unused.

## Coding Rules

- **`errors.Is()`, never `==`** for sentinel errors. Wrapped errors break `==` silently.
- **Domain validation in the service, not the DB.** DB constraints are a safety net only.
- **Sanitize FTS5 input.** Pass user search strings through `sanitizeFTS5()` before MATCH.
- **Use sqlc-generated functions, not raw SQL.** Change query annotations and regenerate if needed.
- **`testhelper.NewTestDB()` must mirror production config** (same pragmas, `SetMaxOpenConns(1)`, etc).
- **Writes are same-site JSON.** Every `/api` POST/PUT/PATCH/DELETE passes `middleware.CrossSiteGuard` (403 `error.request.cross_site` for a cross-site browser request; curl and CLI clients send no `Origin` and pass) and `middleware.RequireBodyType` (415 `error.request.content_type` unless the body is `application/json`, or `multipart/form-data` on a route `uploadPath` in `router.go` lists; no body needs no type). A new upload route goes into `uploadPath`; a router test sets `Content-Type: application/json` (`apiRequest` in the handler tests). Behind a proxy over plain http the browser sends no `Sec-Fetch-Site`, so `Origin` must equal `Host` (the proxy keeps Host) or be listed in `PLANTRY_TRUSTED_ORIGINS` (`config.TrustedOrigins` → `Handlers.TrustedOrigins`).
- **Outbound fetches for a URL someone else supplied** go through `httpfetch.GuardedClient` plus an `importer.WithURLGuard` ctx, and nothing fetched is relayed as-is: the image proxy returns `imagestore.Reencode` output only.

## Testing

**Unit tests:** pure, no DB, no HTTP. Use fakes from `adapters/fake/`.

**Adapter tests:** real SQLite via `testhelper.NewTestDB()`. Never mock the database.

**Migration tests:** `migration_000XX_test.go` in `adapters/sqlite/` — test data shape before and after.

### Coverage Requirements

Every feature must cover happy path **and** edge cases before it's complete:

- Validation: empty/missing required fields, invalid enums, out-of-range numbers, boundary values
- Conflicts: duplicate names, update/delete non-existent, in-use references
- Input sanitization: FTS operators, SQL-sensitive chars, unicode
- Nullable roundtrips: create with value → update to null → verify null
- HTTP edge cases: malformed JSON, non-numeric IDs, invalid query params

## Worktrees

Inside `.claude/worktrees/*`, prefix Go commands with `GOWORK=off` (e.g. `GOWORK=off go test ./...`). The root `go.work` created by `mise run lsp` lists only the main checkout's `./backend`, so without it Go fails with "directory prefix . does not contain modules listed in go.work".
