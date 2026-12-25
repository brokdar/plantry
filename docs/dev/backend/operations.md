# Operations: environment, backup, report, live signal, setup

## Environment Variables

All optional unless noted. Prefix: `PLANTRY_`.

| Variable | Default | Notes |
|---|---|---|
| `PORT` | `8080` | HTTP listen port |
| `DB_PATH` | `/data/plantry.db` | SQLite file path |
| `IMAGE_PATH` | `/data/images` | Image storage directory |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
| `FDC_API_KEY` | — | FoodData Central API key |
| `AI_PROVIDER` | — | `openai` / `anthropic` / `fake` |
| `AI_MODEL` | — | **Required** when `AI_PROVIDER` is set |
| `AI_API_KEY` | — | **Required** for `openai` / `anthropic` |
| `AI_RATE_LIMIT_PER_MIN` | `10` | AI request rate cap |
| `AI_FAKE_SCRIPT` | — | JSON script path; **required** for `fake` provider |
| `SECRET_KEY` | `<dir of DB_PATH>/secret.key` | Encrypts API keys stored in the DB. Any string ≥ 32 chars (`crypto.MinSecretLen`) |
| `DEV_MODE` | `false` | Exposes debug-only endpoints |
| `OFF_DISABLED` | `false` | Skip Open Food Facts lookups (hermetic e2e runs) |
| `PHOTO_SEARCH_URL` | — | Address of a SearXNG server (its settings must allow the `json` format); empty leaves the photo search off |

**Secret key.** `config.EnsureSecretKey` runs at startup. If `PLANTRY_SECRET_KEY` is set it wins and no file is written. Otherwise the key is read from `secret.key` next to the database (`filepath.Dir(PLANTRY_DB_PATH)`), or generated there on first start: 32 random bytes as 64 hex chars, mode 0600. A key file shorter than 32 chars fails startup. In Docker the `/data` volume holds both the DB and the key; losing the key makes stored API keys undecryptable. `crypto.NilCipher` exists only for tests.

**Photo search.** `domain/photosearch` searches the web for photos of a food and sorts them; its `Source` is `adapters/searxng`. `GET /api/photos/search` is only one caller: an agent tool would call `photosearch.Service.Search` and save the choice with `imagestore.Store.SaveFromURL` under a URL guard. A result URL is untrusted: the browser loads the preview, the server fetches the photo through the image proxy.

## Backup

`plantry backup -out <file>` (`cmd/plantry/backup.go`) opens the configured database, runs `VACUUM INTO` a pre-created 0600 file (safe under WAL while the server runs), copies `secret.key` beside it, refuses an existing target and removes the partial file on failure. `cmd/plantry` also carries `version`/`commit` (ldflags) shown by `GET /api/health` and in Settings → Data & system. The restore steps are in the root `README.md`; `adapters/sqlite/testdata/phase2.db` (with its README) is the committed Phase 2 fixture the migrate test upgrades.

## Outcome signals and `plantry report`

The app sends nothing off the server; feedback is what the DB holds. Two tables beyond the run log keep outcomes (migration 00076, no foreign key to `ai_runs`, which is pruned): `chef_help_verdicts` (`PUT /api/chef/help/{runId}/verdict {verdict: helped|not_helped}`, changeable; recipe and request kind come from the run's `scope_json` in one INSERT...SELECT, so a non-`chef_help` run is a 404) and `import_check_outcomes` (`POST /api/import/check/outcome`, sent by the wizard on Save with the check's `run_id`: kept and undone change kinds, finishing touch none/added/skipped, flags shown; flags are never applied or dismissed, so a saved recipe ignored them). Plan swaps are not tracked.

`plantry report -out <file> [-days N]` (`cmd/plantry/report.go`) opens the DB with `mode=ro` and writes Markdown: `sqlite.ReportRepo.Collect` (queries in `queries/report.sql`, percentiles and the closing `plan.evaluation` issue counts in Go) fills `report.Data`, `internal/report` renders it and picks the Problems. Counts, rates, durations and dish names only: never keys, prompts or typed text. Golden: `cmd/plantry/testdata/report.golden.md` (`go test ./cmd/plantry -run TestReportGolden -update`) over `testhelper.SeedReport`.

## Live signal

What goes wrong on a server is kept in its database and read over `GET /api/diagnostics?since=&reports_since=&stats_days=` (read-only; `scripts/live-signal.py` polls it). Package `domain/live`, repo `adapters/sqlite/live_repo.go`, migration 00082 (`live_events`, `live_request_stats`, `problem_reports`, `live_meta`).

- **Events** come from: the request middleware (`transport/http/observe.go`: every 4xx and 5xx with route pattern, message key, cause and handler function; `slow` over 2 s, 45 s for `externalRoutes`; panics), every `slog` line at WARN or above (`live.LogHandler`, so a new warning needs no extra code), the browser (`POST /api/client-events`), the user (`POST /api/problem-reports`) and the server itself (`start`, `stop`, `unclean_stop`).
- **A handler that fails** answers through `toHTTPFor(w, err, resource)` / `toHTTP(w, err)` + `writeError`, or `writeServerError(w, err)`: they note the cause for the event. A plain `writeError(w, 500, ...)` loses it.
- **Privacy.** An event never holds typed text: `live.Scrub` drops quoted strings, URL paths and queries, mail addresses and long tokens, so **quote user text in an error (`%q`, never `%s`)**; log attributes pass only through the `logAttrs` allowlist; a 4xx keeps no detail. Only `problem_reports.note` is the user's text. `TestLive_CanaryStaysOutOfEvents` guards it.
- **Fingerprint** = source, step, class (message key or `live.Template` of the error) and function. Change it or `Template` only with a new `FPVersion`.
- Writing is asynchronous (one writer, buffer 1024), at most 50 events per fingerprint and hour; what was not stored is in `recorder.dropped` / `suppressed`. Kept 90 days and 20,000 events. `live_request_stats` is the denominator: requests per hour, build, route and status class.

## Setup

Package `domain/setup`. `GET /api/setup` returns `{completed, recipe_count, recipe_target}` (`setup.completed` and the count of composed foods against `setup.RecipeTarget` = 10); `POST /api/setup/complete` sets `setup.completed` and returns the same. Migration 00023 marks existing installs (any time slots) as completed.
