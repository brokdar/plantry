# Backend

Go module `github.com/jaltszeimer/plantry/backend`. Hexagonal-lite: `transport → domain ← adapters`. Aggregates are plain structs; a `*.Service` holds the logic and takes repo interfaces, never concrete types. Details per area are in `docs/dev/backend/`; the table below says which file to read.

## Commands

Run from `backend/`. The commands for a whole check and when to run them are in the root `CLAUDE.md`.

```bash
go test ./pkg -run TestName      # the edit loop: no race, test cache on, never -count=1
go build ./...                   # compile
go vet ./...
golangci-lint run
sqlc generate                    # after editing queries or schema
scripts/check-sqlc-usage.sh      # every sqlc query needs a non-test caller
go tool deadcode -test ./...     # must report nothing outside internal/adapters/sqlite/sqlcgen/
go run ./cmd/plantry backup -out F   # consistent copy of the database and secret.key
```

Inside `.claude/worktrees/*` prefix Go commands with `GOWORK=off`. Never run `go test ./...` by hand: `scripts/check.sh --full` and CI do.

## Layers and workflow

- Never write raw SQL outside `internal/adapters/sqlite/queries/*.sql`. Edit the query, run `sqlc generate`, use the generated function in `*_repo.go`.
- Migrations use goose: numbered files in `db/migrations/`, Go files for data changes, run at startup.
- Validate in the service; DB constraints are only a safety net. Compare sentinel errors with `errors.Is`, never `==`.
- Pass user search strings through `sanitizeFTS5()` before `MATCH`.
- No CGO: `modernc.org/sqlite` only, never `mattn/go-sqlite3`. The image is amd64, arm64 and arm/v7; the check cross-builds them.

## Rules that break data if missed

- **Rebuild a table, never drop it.** Dropping a table with foreign keys cascade-deletes its dependants. Use a Go migration registered with `goose.AddMigrationNoTxContext`: pin one connection with `db.Conn`, `PRAGMA foreign_keys = OFF` on it, copy in one transaction, run `PRAGMA foreign_key_check` before commit, restore `foreign_keys = ON`, recreate the triggers the drop removed, and give sqlc the end-state schema in `db/schema_patches/`. A migration needs a test of the data before and after (`migration_000XX_test.go`).
- **Plates, plate components and cook sessions are written only through `plate.Service`.** Handlers, agent tools, presets and the planner all go through it. A cell holds at most one plate, a plate at most one main.
- **One `InTx` per multi-write operation.** A nested `InTx` joins the outer one and there are no savepoints: after a failed nested call the partial writes stay, so return the error.
- **Check every error:** `Exec`, `Scan`, `rows.Err()` and `tx.Commit()` are never discarded with `_`; `defer tx.Rollback()` follows `BeginTx`.
- **SQLite pragmas are per connection:** `SetMaxOpenConns(1)` so every query shares WAL and `busy_timeout`. Test databases mirror that config.
- **Fetching a URL someone else supplied** goes through `httpfetch.GuardedClient` plus `importer.WithURLGuard`; the image proxy returns only `imagestore.Reencode` output.
- **A new `/api` write route** passes `CrossSiteGuard` and `RequireBodyType`; a multipart upload route is listed in `uploadPath` in `router.go`.

## Tests

- Unit tests are pure (fakes from `adapters/fake/`). Adapter tests use real SQLite, never a mock.
- Test databases come from `testhelper.NewTestDB`, `NewTestDBFrom(t, testhelper.SnapshotDB(t, db))` or `DSN`/`DSNWith`, never an own DSN. A test that is slow by nature calls `testhelper.Slow(t, reason)`.
- A feature covers happy path and edge cases: validation, conflicts, sanitization, nullable roundtrips, malformed HTTP input. More in `docs/dev/backend/conventions.md` and `docs/dev/testing.md`.

## Change X, read Y

| You change | Read |
|---|---|
| Commands, coding and test rules, coverage | `docs/dev/backend/conventions.md` |
| Layers, sqlc, migrations, safe table rebuild | `docs/dev/backend/architecture.md` |
| Pragmas, timestamps, the dev clock | `docs/dev/backend/sqlite.md` |
| A setting, week themes, chef sites, library review, kitchen profile | `docs/dev/backend/settings.md` |
| Availability of days and slots | `docs/dev/backend/availability.md` |
| Plate, component, cook session, Undo, meal operations, unit of work, audit trail | `docs/dev/backend/plates.md` |
| Plan window and read models, units, diet class, plan generation, re-plan, shopping list | `docs/dev/backend/planning.md` |
| Chat agent, its tools, programmatic tool calling, prompt caching, taste | `docs/dev/backend/assistant.md` |
| AI run, step, tool call or token storage and queries | `docs/dev/backend/ai-run-log.md` |
| Discovery, recipe import, import check, recipe attributes | `docs/dev/backend/discovery-import.md` |
| Chef jobs | `docs/dev/backend/chef.md` |
| Environment variables, secret key, backup, `plantry report`, live signal, setup | `docs/dev/backend/operations.md` |
