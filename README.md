# Plantry

**A self-hosted weekly meal planner for home cooks who care about what they eat.**

Plantry runs entirely on your own hardware — a Raspberry Pi, NAS, or laptop — in a single ~30 MB Docker container. No cloud. No subscription. No data leaves your machine.

---

## The core idea

Most meal planners model a planned meal as "one recipe." That's wrong.

A real dinner is a **main + sides + sauce**. A breakfast is "oatmeal + fruit + coffee." Plantry's core data unit is the **component** (a self-contained dish), and the planning unit is the **plate** — a composition of 1–N components.

Swapping rice for naan is one click. Adding a side salad is one click. Tofu curry and chicken curry are siblings in a variant group, not duplicated recipes. This single modelling decision — **plates, not recipes** — is what makes everything else simple.

---

## Features

**Plan the week**
- A plan board of 7 days × your time slots (a day scroll on phones), shown for the window that starts on your shopping day
- Say who is home: away, plan or guests per day and slot ("No plate" cells), or save a routine (a fixed composition) and apply it to a day
- **Generate** drafts for the whole window, the empty cells or a mid-week re-plan. A deterministic heuristic works without any AI; with a provider key an LLM chooses, and every proposal passes the same hard-rule checker (diet, repeats, cook days, batch rules)
- Review the drafts, confirm single batches or **Accept and shop**; the checked plan feeds Today and the shopping list
- Batch cooking: cook once, eat the leftovers on later days, optionally freeze portions (only for recipes marked freezable)

**Assistant**
- A panel on the plan board where you ask for changes in plain words; every edit is a change line with Undo
- It only edits drafts. Confirmed plates stay put until you say yes to an unlock request
- Bring your own OpenAI or Anthropic key. Everything else works without one

**Today and Cook**
- Today shows what to cook and eat, with the day's macros against your targets, a freezer shelf and a quick way to rate a meal
- Cook mode: one step per screen, detected timers, the screen stays on

**Recipes and ingredients**
- Recipes are foods composed of ingredients; variants link siblings (tofu curry, chicken curry)
- Nutrition is computed from the ingredients (kcal, protein, fat, carbs), per portion, plate and day
- Ingredients: barcode scan and Open Food Facts, name search in USDA FoodData Central, manual entry
- Import from a URL (JSON-LD first, an LLM only as a fallback), with the ingredient review before anything is saved

**Discover new recipes**
- With an AI provider set, Plantry researches recipes you do not have yet. A daily idea appears over Today, and Recipes has a Discover sheet (a cuisine to explore, or recipes that reuse what you already buy)
- The app fetches every suggested page itself and keeps only real recipes; nutrition is computed from your ingredient catalogue, and ingredients you have never used are marked new
- "Add" opens the normal import review, pre-filled; "Not for me" teaches the next run
- Anthropic models search the web (billed per search, shown in Insights); other providers suggest from the model's knowledge and the pages are still verified

**Shopping**
- Aggregated from the confirmed plan, grouped by store section, summed in base units and rounded up to buyable amounts
- An in-store mode with big rows and the screen kept on

**Settings and insights**
- Household, meals and week, cooking, assistant and system sections; English and German
- Insights lists every AI run with its prompt version, tokens, cost and outcome
- The Chef (a switch in Settings, needs an AI provider): plate tips, themes and New dishes, finds, help in cook mode, recipe sites and a monthly library review, under a monthly spend cap. New installs start with the Chef on; upgrades keep their setting

---

## Quick start

```bash
# Clone the repo
git clone https://github.com/jaltszeimer/plantry.git
cd plantry

# Start with Docker Compose (port 8080)
docker compose up --build
```

Open [http://localhost:8080](http://localhost:8080).

> [!NOTE]
> Data is persisted in a Docker volume (`plantry-data`). The SQLite database lives at `/data/plantry.db` inside the container, next to `secret.key` (see below).

---

## Configuration

All configuration is via environment variables. Set them in `docker-compose.yml` or pass them directly.

| Variable | Default | Description |
|---|---|---|
| `PLANTRY_PORT` | `8080` | HTTP server port |
| `PLANTRY_DB_PATH` | `/data/plantry.db` | SQLite database path |
| `PLANTRY_LOG_LEVEL` | `info` | Log level (`debug`, `info`, `warn`, `error`) |
| `PLANTRY_FDC_API_KEY` | — | USDA FoodData Central API key (optional) |
| `PLANTRY_AI_PROVIDER` | — | `openai` or `anthropic` (optional) |
| `PLANTRY_AI_MODEL` | — | Model name for chosen provider |
| `PLANTRY_AI_API_KEY` | — | API key for the AI provider |
| `PLANTRY_SECRET_KEY` | auto-generated | Key that encrypts API keys saved in the UI (optional, at least 32 chars) |
| `PLANTRY_PHOTO_SEARCH_URL` | — | Address of a [SearXNG](https://docs.searxng.org/) server, for the photo search (optional; `docker-compose.server.yml` brings one) |
| `PLANTRY_OFF_DISABLED` | `false` | Skip Open Food Facts lookups (used by the e2e tests) |
| `PLANTRY_TRUSTED_ORIGINS` | — | Comma-separated `scheme://host[:port]` allowed to save changes from a browser when a reverse proxy changes `Host` (see "Run on a server"); a bad value stops the start |

AI features are entirely optional. Plantry is fully usable without an API key.

API keys entered in Settings are stored encrypted in the database. On first start Plantry generates a random key (64 hex chars) and saves it as `secret.key` next to the database, mode 0600. Keep that file with the database: without it, stored API keys cannot be decrypted. Setting `PLANTRY_SECRET_KEY` overrides the file, and no file is written.

### Backup and restore

Copying `/data` while Plantry runs is not safe (the database is in WAL mode). Use the `backup` command instead; it takes a consistent snapshot while the server keeps running and copies `secret.key` beside it:

```bash
docker compose exec plantry plantry backup -out /data/backup/plantry-$(date +%F).db
docker compose cp plantry:/data/backup ./backup     # take it off the volume
```

(Create the target directory first, e.g. `docker compose exec plantry mkdir -p /data/backup`.) The target file must not exist yet. A `secret.key` already in the target directory is kept if it is the same key; a different one is refused (older backups there need it). Without a `secret.key` file (key from `PLANTRY_SECRET_KEY`) the backup still succeeds with a warning: keep that key separately.

To restore: stop Plantry, put the backup file at `/data/plantry.db` and its `secret.key` at `/data/secret.key` (remove any `plantry.db-wal` and `plantry.db-shm` next to the old database), then start Plantry. Pending migrations run on start, so a backup from an older version restores into a newer one.

### Getting a report from the server

`plantry report` summarises how Plantry ran over the last 30 days (`-days N` changes it) as Markdown: AI runs by kind with errors, durations and cost, Chef spend against the monthly cap, how help answers, finds, tips and import checks ended, planning violations, ratings and a short "Problems" list. It opens the database read-only, so it is safe while the server runs, and it holds counts, rates, durations and dish names only: no API keys, prompts or text you typed. Nothing is sent anywhere; you hand the file over yourself.

```bash
docker compose exec plantry plantry report -out /data/report.md
docker compose cp plantry:/data/report.md ./report.md
```

The target file must not exist yet. When the report is not enough, `plantry backup` (above) carries the data itself.

### Watching a running server

Plantry keeps its own record of what goes wrong: failed and slow requests with their cause, warnings, browser crashes, restarts that were not clean, and what you send with **Something's wrong** in the app. It stays in the database (so it survives a new container) and is never sent anywhere; `GET /api/diagnostics` shows it to anyone who can open the app. Events hold no typed text; the note of a problem report is kept as you wrote it.

From a checkout on another machine, `scripts/live-signal.py` collects it (read-only), groups it by cause, checks foods and recipes for values that cannot be right, and prints only what is new:

```bash
export PLANTRY_LIVE_URL=http://my-server:8080
python3 -I scripts/live-signal.py pull      # what is new since the last pull
python3 -I scripts/live-signal.py report    # the whole picture
```

Its state, the raw log and `inbox.md` are in `~/.local/share/plantry-live`.

## Run on a server

`docker-compose.server.yml` runs the published image (`ghcr.io/brokdar/plantry`, multi-arch: amd64, arm64, arm/v7) instead of building one. It restarts on boot, rotates the log (5 files of 10 MB) and takes the time zone from `TZ`.

**First install.** On the server, with Docker and the compose plugin:

```bash
mkdir plantry && cd plantry
curl -fsSLO https://raw.githubusercontent.com/brokdar/plantry/main/docker-compose.server.yml
cat > .env <<'ENV'
# TZ=<your time zone>            # set it: "today" follows it
# PLANTRY_VERSION=1.2.3          # pin a release (tag without the "v"); default: latest
# PLANTRY_AI_PROVIDER=anthropic  # optional, see Configuration
# PLANTRY_AI_MODEL=
# PLANTRY_AI_API_KEY=
# PLANTRY_TRUSTED_ORIGINS=       # only if a reverse proxy does not keep Host, see below
ENV
docker compose -f docker-compose.server.yml pull
docker compose -f docker-compose.server.yml up -d
```

Set `TZ` (in `.env`) to your own time zone: Plantry's "today" is the container's local date. If the package is private, log in once with a token that has `read:packages`: `docker login ghcr.io -u <github-user>`.

**Photo search.** The file also starts [SearXNG](https://docs.searxng.org/), which finds photos for ingredients and recipes. Its port is not published, only Plantry asks it, and it needs about 130 MB of memory. To do without it, set `PLANTRY_PHOTO_SEARCH_URL=` (empty) in `.env` and start with `up -d plantry`.

**Update.** Note the running version first (you need it to roll back, especially on `latest`), back up, then pull, restart, check:

```bash
curl -s localhost:8080/api/health        # note the "version" before you pull
docker compose -f docker-compose.server.yml exec plantry mkdir -p /data/backup
docker compose -f docker-compose.server.yml exec plantry plantry backup -out /data/backup/plantry-$(date +%F).db
docker compose -f docker-compose.server.yml pull
docker compose -f docker-compose.server.yml up -d
curl -s localhost:8080/api/health        # {"status":"ok","version":"..."}
```

For a thorough check, `scripts/deploy-smoke.sh -image ghcr.io/brokdar/plantry:<tag>` starts the image on a scratch volume and port, runs the upgrade, restart, backup and time-zone checks, and cleans up after itself (`-h` lists the options; `SMOKE_LIVE=1` with your AI settings in the environment adds one real help question, a few cents).

**Behind a reverse proxy.** A browser may only save changes (POST, PUT, DELETE) from the address Plantry sees. Modern browsers send `Sec-Fetch-Site`, which makes this work behind any proxy over https. Over plain http, a proxy must pass the original `Host` on, or every save fails with 403 `error.request.cross_site`:

```nginx
location / { proxy_pass http://plantry:8080; proxy_set_header Host $host; }   # nginx
```
```
plantry.example.com { reverse_proxy plantry:8080 }                            # Caddy (keeps Host)
```
Traefik forwards `Host` unchanged by default. If the proxy cannot keep it, list the address the browser shows in `.env`: `PLANTRY_TRUSTED_ORIGINS=https://plantry.example.com` (comma-separated for several). A refused save logs `http.cross_site_rejected` with `origin` and `host`, which shows what to list.

**Logs.** Everything goes to stdout as one JSON object per line: `docker compose -f docker-compose.server.yml logs --since 1h plantry`. The first line of a start is `server.start` (version, schema version, Chef on or off, provider and model, time zone and local time). Problems are `"level":"ERROR"` lines: a 5xx request (`http.request`, with `request_id`), a panic (`http.panic`, with the stack), a failed AI run (`ai.run.end`, with `run_id` and `request_id`, which match the `ai_runs` table) and a failed Chef job (`chef.jobs.failed`). Keys are never logged.

**Roll back.** Set `PLANTRY_VERSION` in `.env` to the version you noted before the update (a server on `latest` records no previous tag) and run `up -d`. A newer version may have migrated the database, which the older one cannot read: restore the backup you took before the update (see "Backup and restore") together with the older image.

---

## Development

### Requirements

- [Go 1.26+](https://go.dev/dl/)
- [Bun](https://bun.sh/) (frontend package manager)
- [Docker](https://www.docker.com/) (for end-to-end testing)

### Git hooks (once per clone)

```bash
mise install                                              # pinned tools, incl. prek and gitleaks
scripts/install-hooks.sh                                   # prek pre-commit/commit-msg hooks + the pre-push secret scan
```

Never bypass them (`--no-verify`, `SKIP=`); see `docs/dev/secrets.md`.

### Backend

```bash
cd backend
go build ./...          # compile
go test ./...           # all tests
go vet ./...            # vet
golangci-lint run       # lint
sqlc generate           # regenerate query code after schema changes
```

### Frontend

```bash
cd frontend
bun install             # install dependencies
bun run dev             # dev server on port 5173 (proxies /api to :8080)
bun run check           # lint + typecheck + unit tests
bun run e2e             # Playwright tests (starts its own backend and dev server)
```

### Plan generation eval

The offline suite runs plan generation against 8 scenarios and a 30-recipe library on in-process databases. It needs no network by default.

```bash
cd backend
go run ./cmd/plantry-eval                                  # heuristic chooser, 3 runs per scenario
go run ./cmd/plantry-eval -chooser llm                     # scripted LLM mode (fake client)
go run ./cmd/plantry-eval -compare earlier.jsonl           # diff against an earlier report
PLANTRY_EVAL_LIVE=1 PLANTRY_AI_PROVIDER=anthropic PLANTRY_AI_API_KEY=... \
  go run ./cmd/plantry-eval -chooser llm -model <model>    # real provider, costs money
```

It writes `plantry-eval.jsonl` (gitignored), prints a summary and exits non-zero when a run failed an expectation. Flags and scenarios: `docs/dev/backend/planning.md` ("Offline eval").

### Local check

```bash
scripts/check.sh            # while building: lint, types and tests of what changed
scripts/check.sh --full     # once before a PR: everything, including the Playwright suite (~3 min)
```

How to write fast tests and handle flaky ones: `docs/dev/testing.md`. `E2E_LANE=N` gives a worktree its own ports and database. The e2e suite never calls a real AI provider or the web: it runs the `fake` provider and a local fixture site for discovery (`frontend/e2e/fixtures/discovery-site`).

### Docker

```bash
docker compose up --build    # build and run
docker compose up            # run existing image
```

---

## Architecture

Plantry is a single Go binary with the React SPA embedded at build time.

```
plantry/
├── backend/            # Go — chi router, SQLite, goose migrations, sqlc
│   ├── cmd/plantry/    # Entry point
│   └── internal/
│       ├── adapters/   # SQLite repos, LLM clients, nutrition API adapters
│       ├── transport/  # HTTP handlers (thin translation layer)
│       └── config/     # Env var loading
└── frontend/           # React 19, TypeScript, Vite, TanStack Router/Query
    └── src/
        ├── routes/     # File-based routing (auto-generated tree)
        └── components/ # shadcn/ui primitives + domain components
```

**Backend:** hexagonal-lite — domain (pure Go, no DB/HTTP), adapters (infrastructure), transport (HTTP translation). Aggregates are plain exported structs; services hold all business logic.

**Frontend:** TanStack Router with file-based auto code-splitting; TanStack Query for server state; Tailwind v4 with CSS-variable design tokens.

**AI:** behind one `llm.Client` port (OpenAI, Anthropic, and a scripted fake for tests). Every call is metered into the run log. Plan generation, the assistant and discovery share it; see `docs/ARCHITECTURE.md` §7.

**Database:** Single SQLite file, WAL mode, managed by goose migrations. `sqlc` generates compile-time type-safe query code. After any schema or query change, run `sqlc generate`.

**Deployment:** Multi-stage Docker build — Bun builds the SPA → Go embeds the `dist/` output → Alpine runtime image (~30 MB). No CGO; the release image is built for `linux/amd64`, `linux/arm64` and `linux/arm/v7` (Raspberry Pi), cross-compiled natively. The version shown in Settings → Data & system comes from the `VERSION` build arg.

### Testing strategy

| Layer | Approach |
|---|---|
| Domain | Pure unit tests, no DB, no HTTP |
| Adapters | Real SQLite via `testhelper.NewTestDB()` — no mocks |
| Handlers | HTTP fixture tests |
| Frontend | Vitest unit tests |
| End-to-end | Playwright (requires backend + frontend running) |

> [!IMPORTANT]
> Adapter tests always hit a real SQLite database. Mocking the database is not done in this project.

---

## Design tokens

The UI uses a light neutral ground with a faint green bias, white rounded cards, one green accent for actions, and six vivid batch line colours. Figtree is the only typeface. See `DESIGN.md`.

```css
--ground:  #FBFBFA;   /* page background */
--ink:     #1C2233;   /* primary text    */
--accent:  #27407A;   /* actions, focus  */
--line:    #E3E5EA;   /* borders         */
```

Full token list (light and dark): `docs/UX_DESIGN_SPEC.md` §3. Authoritative source: `frontend/src/index.css`.

---

## License

MIT — see [LICENSE](LICENSE).
