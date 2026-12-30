# Plantry — Software Architecture

This document is the technical contract for the Plantry redesign. It defines the stack, the layering, the data model, the API surface, the AI integration shape, the frontend architecture, and the cross-cutting concerns. Read this before writing any code.

---

## 1. Goals and Non-Goals

### Architectural Goals

1. **Testable in pure units.** Every business rule must be exercisable with a Go test that touches no database, no HTTP, no LLM. This forces a clean domain layer.
2. **Replaceable infrastructure.** SQLite, OpenAI, Anthropic, filesystem image storage, OFF, and FDC must all be hidden behind ports. Swapping any one of them must not touch the domain.
3. **Single binary, no CGO.** The production artefact is one pure-Go binary with the React SPA's static build embedded. Must cross-compile to 32-bit ARM (arm/v7) and arm64 for Raspberry Pi; `scripts/check.sh --full` and CI build both.
4. **Deterministic migrations.** Schema changes go through goose, run on startup, and never touch user data in handlers.
5. **One source of truth for nutrition math.** Exactly one implementation. Used by handlers, AI tools, shopping list, and frontend (via API, not reimplementation).
6. **Vertical tests.** Every feature has a unit test in the domain, an adapter test at the boundary, and an e2e test through the browser.

### Non-Goals

- Horizontal scaling (single-process by design).
- Multi-tenancy (single household per deployment).
- Schema-level extensibility (new fields go through migrations, not generic JSON blobs — with two named exceptions).
- Offline sync / conflict resolution (the client talks to a single backend).

---

## 2. Technology Stack

### Backend

| Concern           | Choice                                           | Rationale                                              |
| ----------------- | ------------------------------------------------ | ------------------------------------------------------ |
| Language          | Go 1.26                                          | Pure-Go ecosystem, cross-compile, tiny binary          |
| Router            | chi v5                                           | Minimal, middleware-friendly, well-tested              |
| Database          | SQLite via `modernc.org/sqlite`                  | Pure Go, no CGO, single file, WAL, FTS5                |
| Migrations        | `pressly/goose` v3                               | Pure Go, embeddable, versioned                         |
| Query layer       | `sqlc`                                           | Compile-time type-safe SQL → Go, zero runtime cost     |
| Dynamic queries   | `Masterminds/squirrel` (sparingly)               | For the 3–4 endpoints with optional filters            |
| Assertions        | `stretchr/testify`                               | Project convention, clear failure messages             |
| LLM (OpenAI)      | stdlib `net/http`                                | No SDK lock-in, minimal dependency surface             |
| LLM (Anthropic)   | stdlib `net/http`                                | Same                                                   |
| SSE               | stdlib `net/http` with flusher                   | Native, zero deps                                      |
| Image handling    | `disintegration/imaging` + stdlib `image/jpeg`   | Pure Go resize/crop/encode with quality control        |
| Config            | env vars via stdlib                              | Twelve-factor, no config file                          |
| Logging           | `log/slog`                                       | Stdlib, structured, zero deps                          |

**Hard constraints:** no CGO, no C-dependent libraries, no native extensions. Every dependency must cross-compile to `GOARCH=arm GOARM=7` and `GOARCH=arm64` from macOS/Linux.

### Frontend

| Concern          | Choice                                   | Rationale                                              |
| ---------------- | ---------------------------------------- | ------------------------------------------------------ |
| Bundler          | Vite 6                                   | SPA-first, fast dev, tiny prod output                  |
| UI runtime       | React 19 + TypeScript                    | Battletested, vast ecosystem, long-term stable         |
| Styling          | Tailwind v4                              | OKLch first-class, zero runtime cost                   |
| Component library| shadcn/ui                                | Gold-standard copy-paste primitives, a11y by default   |
| Icons            | Lucide React                             | Tree-shakeable, consistent                             |
| Routing          | TanStack Router                          | Fully type-safe params, file-based, SPA-native         |
| Server state     | TanStack Query                           | Caching, mutations, targeted invalidation              |
| Client state     | One external store (no library)          | Only the assistant stream; the rest is URL params, local state, `localStorage` |
| Forms            | `react-hook-form` + `zod`                | Uncontrolled, fast, schema-validated                   |
| Drag-and-drop    | `dnd-kit`                                | Accessible, composable, the React standard            |
| Barcode scanning | `barcode-detector`                       | `BarcodeDetector` API with a cross-browser fallback    |
| HTTP             | `fetch` wrapped in typed client          | Consumed through TanStack Query hooks                  |
| i18n             | `react-i18next`                          | Mature, lazy load, locale switching                    |
| Unit tests       | Vitest + React Testing Library           | Fast, colocated with Vite                              |
| e2e tests        | Playwright                               | Mature, trace viewer, multi-browser                    |
| Package manager  | Bun                                      | Fast installs, lockfile convention                     |

### Colors

A green-neutral palette (light ground, white cards, green accent, six batch line colours) with Figtree for everything. Tokens and values: `DESIGN.md`. Implementation: `frontend/src/index.css`, where the shadcn theme variables are mapped onto the design tokens.

### Deployment

Single Docker image (multi-stage build):

1. **Stage A (Bun):** installs frontend deps, builds static SPA.
2. **Stage B (Go):** copies Stage A output (`dist/`) into `backend/internal/webui/files/`, compiles backend with `//go:embed` of that directory, outputs single binary.
3. **Stage C (Alpine):** copies binary only. Final image ~30 MB. Volume `/data` holds the SQLite file, `secret.key` and the `images/` directory.

The Go stage runs on the build platform and cross-compiles with `GOOS`/`GOARCH`/`GOARM` taken from `TARGETOS`/`TARGETARCH`/`TARGETVARIANT` (`CGO_ENABLED=0`), so the release image covers `linux/amd64`, `linux/arm64` and `linux/arm/v7` without emulation. `-ldflags -X main.version=…` sets the version shown in Settings → Data & system and returned by `GET /api/health`. CI and `scripts/check.sh --full` also build `GOARCH=arm64` and `GOARCH=arm GOARM=7` binaries.

Environment variables:

```
PLANTRY_PORT=8080
PLANTRY_DB_PATH=/data/plantry.db
PLANTRY_FDC_API_KEY=            # optional
PLANTRY_AI_PROVIDER=            # openai | anthropic | (empty)
PLANTRY_AI_MODEL=
PLANTRY_AI_API_KEY=
PLANTRY_SECRET_KEY=             # optional; default: generated into /data/secret.key
PLANTRY_LOG_LEVEL=info
```

---

## 3. Layering (Hexagonal-Lite)

Three layers, strict inward dependency: **transport → domain ← adapters**. The domain depends on nothing but stdlib. Adapters depend on the domain (they implement its ports). Transport depends on both (it wires them up).

### Backend directory layout

```
backend/
├── cmd/plantry/main.go               # wiring: env, db, adapters, router, server
├── internal/
│   ├── domain/                       # PURE. No imports from adapters or transport.
│   │   ├── food/                     # Food aggregate (leaf | composed), nutrition resolver, history
│   │   ├── plate/                    # plates, components, cook sessions, snapshots, events
│   │   ├── planview/                 # read models: plan and today
│   │   ├── planning/                 # plan generation: checker, choosers, runner, re-plan
│   │   ├── diet/                     # diet classes
│   │   ├── window/                   # plan window arithmetic
│   │   ├── nutrition/                # Macros value type
│   │   ├── shopping/                 # shopping list derivation + section classifier
│   │   ├── units/                    # unit conversion and display rounding
│   │   ├── feedback/                 # plate feedback
│   │   ├── profile/                  # user profile aggregate + targets
│   │   ├── preset/                   # saved day / week compositions
│   │   ├── slot/, availability/      # time slots, cell modes
│   │   ├── photosearch/              # web photos of a food, best first
│   │   ├── settings/, setup/         # settings registry, first-run status
│   │   ├── actor/                    # user | agent, carried in ctx
│   │   ├── agent/                    # chat agent, tool registry, prompt composition
│   │   ├── airun/                    # metered LLM client and run log
│   │   ├── llm/                      # LLM port interface + tool schema types
│   │   ├── importer/                 # URL → draft recipe port + orchestration
│   │   └── errors.go                 # domain sentinel errors
│   ├── adapters/
│   │   ├── sqlite/                   # sqlc-generated queries + repo adapters + migrations runner
│   │   ├── openai/                   # implements domain/llm.Client
│   │   ├── anthropic/                # implements domain/llm.Client
│   │   ├── off/                      # Open Food Facts client
│   │   ├── searxng/                  # web photo search (implements domain/photosearch.Source)
│   │   ├── fdc/                      # USDA FDC client
│   │   ├── imagestore/               # filesystem image storage + imaging (resize/crop/encode)
│   │   ├── jsonld/                   # schema.org Recipe parser
│   │   ├── crypto/                   # API-key encryption
│   │   ├── fake/                     # in-memory fakes and the fake LLM
│   │   ├── httpfetch/                # generic HTTP fetch
│   │   └── llmresolver/              # picks the LLM provider at runtime
│   ├── transport/
│   │   └── http/
│   │       ├── router.go             # chi route registrations
│   │       ├── handlers/             # thin translation (one file per aggregate); errormap.go maps domain errors → status + message_key
│   │       ├── middleware/           # actor, ratelimit, security headers
│   │       └── sse/                  # server-sent events helper
│   ├── eval/                         # offline eval suite (scenarios, library) behind cmd/plantry-eval
│   ├── config/                       # env loading + validation
│   ├── webui/                        # embeds the built React SPA (frontend dist)
│   └── testhelper/                   # NewTestDB, HTTP fixtures, time freezer
└── db/
    ├── migrations/                   # goose SQL + Go migrations
    └── schema_patches/               # end-state schema for sqlc where a Go migration changes it
```

### Dependency rule

- `domain/*` imports from `domain/*` and stdlib only.
- `adapters/*` imports `domain/*` (implements ports) and stdlib + vendored libs.
- `transport/*` imports `domain/*`, `adapters/*`, and stdlib.
- `cmd/plantry` imports everything and wires it.

A `go vet` or architecture-test run in CI enforces this: the domain must not grep-match `adapters/` or `transport/`.

### Why hexagonal-lite and not full DDD

We do not model aggregates with private fields and rich behavior on every entity. The pattern is:

- **Aggregates** are plain structs with exported fields and zero methods (they're transport-friendly).
- **Services** (one per package, e.g. `food.Service`, `plate.Service`) hold all business logic, take repos as dependencies, and are the only thing handlers call.
- **Pure calculators** (e.g. `nutrition`, `shopping`) are plain functions. Stateless. No deps. Trivial to test.

This avoids OOP ceremony while still forcing unit-testable logic.

---

## 4. Data Model

SQLite, one file. Numbered goose migrations in `backend/db/migrations/` (SQL, plus Go migrations for data moves and table rebuilds); `backend/db/schema_patches/` gives sqlc the end-state schema where a Go migration changes it. Timestamps are `TEXT` (`datetime('now')`); dates are `YYYY-MM-DD` text.

### 4.1 Entity-relationship summary

```
variant_groups 1─n foods
foods (kind = leaf | composed)
  ├─n food_portions        (unit → grams)
  ├─n food_components      (composed parent → child food, amount, unit, grams)
  ├─n food_instructions
  └─n food_tags

time_slots 1─n plates 1─n plate_components ─n 1 foods
                  │                 └─0..1 cook_sessions (composed components only)
                  └─0..1 plate_feedback
cook_sessions n─1 foods, n─1 time_slots (cook cell)

presets 1─n preset_plates 1─n preset_components ─n 1 foods
presets 1─n preset_tags

availability_defaults (weekday × slot), availability_overrides (date × slot) ─0..1 presets
plate_events          (audit trail, no foreign keys)

user_profile (singleton)
app_settings (key-value)
ai_conversations 1─n ai_messages
ai_runs 1─n ai_run_steps;  ai_runs ─0..1 ai_prompts;  ai_tool_schemas
```

### 4.2 Tables

The authoritative DDL is the migrations; this is the shape as of migration 00033.

| Table | Purpose and key facts |
|---|---|
| `foods` | One table for both kinds. `kind = 'leaf'` has a `source` (`manual` / `off` / `fdc`), per-100 g macros and micros, and an optional `shop_section` (00031; leaves only: `produce`, `bakery`, `dairy_eggs`, `meat_fish`, `dry_goods`, `cans_jars`, `spices_oils`, `frozen`, `other`). `kind = 'composed'` (a recipe) has `reference_portions`, `role`, `prep_minutes`, `cook_minutes`, `keep_days` (1-7), `freezable`, `source_url`, `description`, `variant_group_id`. Both have `image_path`, `favorite`, `notes`. CHECKs enforce the kind-specific columns. |
| `food_components` | A composed food's ingredients: `parent_id`, `child_id` (another food), `amount`, `unit`, `grams`, `sort_order`. |
| `food_portions` | Per-food unit-to-grams table, `(food_id, unit)`. |
| `food_instructions`, `food_tags`, `variant_groups` | Steps, tags, and groups of variant recipes. |
| `time_slots` | `name_key`, `icon`, `sort_order`, `active`. Not seeded; the user defines them. |
| `food_rules` | The household's standing food rules (00094): `weekdays`, `slot_id` (deleted with the slot), `want`, `food`, `position`. |
| `plates` | One plate per cell: `date`, `slot_id`, `eaters` (REAL, > 0), `note`. `(date, slot_id)` is unique; `AUTOINCREMENT` since 00030. |
| `plate_components` | Either a composed component (`portions` per eater, `cook_session_id` required) or a leaf (`amount`, `unit`, `grams`, `grams_source`, no session). `sort_order` orders them. A CHECK enforces the two shapes. |
| `cook_sessions` | "Food X is cooked at (`cook_date`, `cook_slot_id`) producing `portions`", with `frozen_portions` (<= portions) and `note`. Nothing records that it was cooked (no ledger). `AUTOINCREMENT`. Plate components eat from it. |
| `plate_feedback` | `plate_id` primary key, `status` in `loved` / `disliked`, `note`. |
| `plate_events` | Audit trail (D20): `plate_id`, `cook_session_id`, `date`, `slot_id`, `action`, `actor` (`user` / `agent`), `ai_run_id`, `before_json`, `after_json`, `at`. No foreign keys, so rows outlive what they describe. |
| `presets`, `preset_plates`, `preset_components`, `preset_tags` | Saved day or week compositions by slot; `presets.id` is `AUTOINCREMENT` (00033). Components hold a quantity like plate components, without sessions. |
| `availability_defaults`, `availability_overrides` | Cell mode `plan` / `routine` / `none`; routine needs a `preset_id`. Defaults are by weekday (0 = Monday) and slot, overrides by date and slot. |
| `user_profile` | Singleton: macro targets, `dietary_restrictions` (JSON list), `preferences` (JSON), `system_prompt`, `locale`, `diet_type`, `meat_days_per_week_max`, `household_portions`. |
| `app_settings` | Key-value with an `encrypted` flag for API keys. Registry in `domain/settings/specs.go`. |
| `ai_conversations`, `ai_messages` | Chat history (conversations carry no week reference). |
| `ai_runs`, `ai_run_steps`, `ai_prompts`, `ai_tool_schemas` | Metered LLM log; see `docs/dev/backend/ai-run-log.md`. |

Derived data is not stored: a food's last-eaten date, times cooked and used-in count come from plates and cook sessions at read time (D16), and the shopping list and plan views are computed from plates and sessions.

### 4.3 Why two JSON columns

`user_profile.dietary_restrictions` and `user_profile.preferences` are intentionally JSON:

- **`dietary_restrictions`** is a free-form list (vegetarian, gluten-free, no pork, no cilantro). Structured tables would overfit.
- **`preferences`** is AI-managed. The agent writes observations there (`"prefers_quick_weekday_meals": true`, `"dislikes": ["mushrooms"]`). The schema evolves as the agent learns. JSON is correct.

Everything else is relational.

### 4.4 Ids and table rebuilds

`plates`, `cook_sessions` and `presets` use `AUTOINCREMENT` so an id never names two rows over time (a stale undo payload or routine then names nothing). A table rebuild runs as a Go no-transaction migration with foreign keys off on a pinned connection and a `foreign_key_check` before commit, so a drop never cascades into dependants (see `docs/dev/backend/architecture.md`).

---

## 5. Domain Model (Go)

One package per aggregate under `backend/internal/domain/`. Plain structs; services hold the logic and take repository interfaces. `docs/dev/backend/architecture.md` has the details.

### 5.1 Packages

| Package | Role |
|---|---|
| `food` | The Food aggregate (leaf or composed), recipe trees (`LoadTrees`), per-portion nutrition (`NutritionResolver`), derived history (`Derive`), shop sections |
| `plate` | Plates, components, cook sessions and their batch rules; the single write path (`plate.Service`), snapshots (`PlanSnapshot`, `Apply`), audit events |
| `planning` | Plan generation: the hard-rule checker (`Check`), score, the heuristic and LLM choosers, the async runner and the mid-week re-plan (§5.3) |
| `diet` | Diet classes (`vegan` < `vegetarian` < `pescetarian` < `omnivore`, `unknown`): ordering, compatibility, name classifier |
| `planview` | Read models: `Plan` (`GET /api/plan`) and `Today` (`GET /api/today`); never writes |
| `window` | Pure plan-window arithmetic: a window is 7 days starting on `plan.shopping_day` |
| `shopping` | Shopping list from cook sessions and leaf components, sorted into store sections |
| `availability`, `slot`, `preset` | Cell modes, time slots, saved compositions |
| `nutrition` | The `Macros` value type |
| `units` | Unit normalisation, count-to-grams, display rounding |
| `settings`, `profile`, `setup` | Settings registry, user profile, first-run status |
| `feedback` | Plate feedback |
| `agent`, `llm`, `airun`, `importer` | AI chat agent and tools, LLM port, run log, recipe import |
| `discovery` | Recipe discovery: research, verify, annotate, store, the daily pool (§5.5) |
| `actor` | Who made a change (`user` / `agent`), carried in ctx |

### 5.2 Core rules

**Unit of work (D21).** `domain.Transactor.InTx(ctx, fn)` runs `fn` in one transaction; every repository called with the ctx joins it, and a nested `InTx` joins the outer one. Multi-row mutations (plate and session changes, preset apply, availability `none` with plate removal) use it.

**Plate aggregate.** A cell holds at most one plate. A plate has `eaters` and ordered components; a composed component eats `portions` per eater from a cook session, a leaf component has `amount` + `unit`. All writes go through `plate.Service`, which returns a `PlanSnapshot` for deletes (restored by `POST /api/plan/restore` or `Apply`) and writes plate events last, in the same unit of work.

**Cook sessions and D11.** A session links to its components as fresh, leftover or frozen, in cell order. When a change alters what the links consume, a session that exactly covered them still does; a session with a surplus or deficit keeps its portions. Sessions left without links are deleted.

**Nutrition.** One source: `food.NutritionResolver` computes per-portion macros (`PerPortion`, `PerPortionDetailed` with a completeness flag and the leaves lacking core macros, and the batched `PerPortionDetailedMany`) from the leaves' per-100 g values and `food_components`, recursively, divided by `reference_portions`. Plate and day totals in `planview` multiply those by portions and eaters. Every nutrition number in the API, the AI tools included, flows through it; `nutrition.Macros` is the shared value type.

**Rounding.** Amounts are stored and summed exact; `units.Display` rounds for reading and `units.Buy` rounds count units up for shopping.

### 5.3 Plan generation and run lifecycle

`planning.Service` turns a request into drafts in one pipeline: resolve the window, cells and fixed context (confirmed rows, history, diet, settings) in Go; one **proposal** from a `Chooser`; `Check` against the hard rules H1–H8; a bounded repair loop for the LLM; persist as `draft` plates and sessions through `plate.Service`; score. The checker is pure, so the heuristic and the LLM are held to the same rules, and a proposal is never trusted before `Check`.

Choosers: the **heuristic** (deterministic, no AI, prompt version `h1`) and the **LLM chooser** (one forced `submit_plan` tool call per attempt, at most two repairs, prompt version `p1`). A request without `chooser` takes the LLM only when a provider resolves, else the heuristic.

Run lifecycle:

1. `POST /api/plan/generate` (or `regenerate`) validates, reserves the window in the in-memory `Progress` registry (one running generation per window) and inserts an `ai_runs` row (`running`). It answers `202 {run_id}` at once.
2. A goroutine on a detached ctx (3 minute timeout; a panic becomes an error) walks the stages `resolving`, `choosing`, `checking`, `repairing`, `saving`; each LLM call is a step in `ai_run_steps`.
3. It writes the drafts and finishes the run `ok`, `partial` (violations left after the repairs) or `error` (with an `error_key`), then releases the window. At startup, rows still `running` from a crashed process are ended as errors.
4. The client polls `GET /api/plan/runs/{id}` every 500 ms (there is no SSE for runs) and reloads the plan views once when the run is final. A reloaded page re-attaches through `running_run_id` on `GET /api/plan`.
5. The user reviews the drafts on the board and confirms single batches, accepts the window (confirms all drafts) or discards it. The run's `outcome` (`accepted`, `partially_accepted`, `discarded`) is written by those actions in the same transaction; accept and discard have Undo.

The **mid-week re-plan** reuses the pieces: it marks cells No plate, removes the plates they held with `plate.Service.RemovePlates` (batches cooked before the re-plan keep their portions, spare portions of the others freeze or shrink, an orphaned cook moves to the earliest remaining plate), then starts an `empty_cells` generation limited to the range on the window reservation it already holds. It has no Undo. Tests: the checker and choosers with fixtures, the runner with a synchronous `Go`, and the offline `cmd/plantry-eval` suite (scenarios on an embedded recipe library) for quality over several runs.

### 5.4 LLM port

```go
// internal/domain/llm/client.go
package llm

type Message struct {
    Role       string         // "system" | "user" | "assistant" | "tool"
    Content    string
    ToolCalls  []ToolCall
    ToolCallID string         // for tool role
}

type ToolCall struct {
    ID    string
    Name  string
    Input json.RawMessage
}

type Tool struct {
    Name        string
    Description string
    Schema      json.RawMessage   // JSON schema for inputs
}

type Response struct {
    Message  Message
    Finish   string   // "stop" | "tool_use" | "length"
}

type Client interface {
    Complete(ctx context.Context, req Request) (*Response, error)
    Stream(ctx context.Context, req Request, out chan<- Event) error
}

type Request struct {
    Model       string
    System      string
    Messages    []Message
    Tools       []Tool
    Temperature float64
    MaxTokens   int
}
```

OpenAI and Anthropic adapters implement `Client`. Neither leaks into the domain. Agent orchestration (the tool-calling loop) lives in `domain/agent` and is provider-agnostic.

**Web search and pause_turn.** `Request.WebSearch` (`llm.WebSearch{MaxUses}`) asks the provider for its server-side search tool; `Response.WebSearchRequests` counts the searches billed. A `nil` value sends no search tool. A server-tool turn the provider interrupts ends with `StopReasonPauseTurn`; the caller replays the assistant content (server blocks, thinking blocks verbatim) and continues. A client may implement the optional `llm.Capabilities` port (`WebSearch(ctx, model) (bool, error)`) to say whether the configured model can search; a client without it supports nothing. The Anthropic client sends the `web_search_20250305` server tool, asks `GET /v1/models/{model}` for the capability (cached 24 h; a missing field or failed call means unsupported) and, when a search request gets a 400 that mentions web search, repeats the turn without the tool and caches "unavailable". OpenAI has no search tool here, so discovery runs ungrounded there.

**Anthropic model table.** `adapters/anthropic/models.go` is a hand-maintained table `{Prefix, DisplayName, Sampling, ForcedTool}` (the API has no public model list): the longest matching prefix gives the request rules, ids that match nothing take the newest family's rules, and the settings UI lists the table in order. `Sampling` is false for models that reject `temperature` (only the 4.x families accept it). `ForcedTool` is false for always-thinking models (Fable 5.1, Opus 5.5, Sonnet 5.5) that refuse a forced `tool_choice`: the request becomes `auto` plus a system line telling the model to call the tool. Operators may type any model id.

**Cost.** `airun.Price` is USD per million tokens (input, output, cache read, cache write) plus `PerSearch` (USD per web search; Anthropic families 0.01, OpenAI 0). The built-in table carries a date (`airun.PricesAsOf`) shown in Insights; `ai.price_overrides` replaces entries, including an optional `per_search`. `ai_runs` and `ai_run_steps` store `web_search_requests`.

### 5.5 Discovery

`discovery.Service.Run(ctx, Request{Mode, Cuisine, Focus, Day})` finds recipes the user does not have yet. It is asynchronous like generation (detached ctx, 3 minute timeout, one run at a time: 409 `error.discovery.running`) and writes one `ai_runs` row with `kind = discovery`. Modes: `daily` (one cuisine from `discovery.cuisines`, rotated by day number, else a cuisine the user has not cooked), `explore` (a given cuisine) and `known` (built from the ingredients the user's recipes already use, plus an optional focus ingredient).

Pipeline:

1. **Research.** One call (`d1` prompt: diet and restrictions, the last rejected suggestions with reasons, the names of the user's recipes, UI language, "prefer pages with schema.org Recipe") with web search on when the model can search (`MaxUses` 5). At most three `pause_turn` continuations and one repair call when the reply holds no readable candidate JSON. The model returns up to six `{url, title, cuisine, why}`. It never supplies a nutrient value.
2. **Verify.** Each URL goes through `importer.Service.Extract` (three at a time, 20 s each) with `NoLLMFallback`, so a page without structured data is discarded, not paid for. Discards are counted in the run's notes (`blocked_url`, `duplicate`, `no_recipe`, `not_html`, `fetch_failed`, `timeout`). A final URL that is already a saved recipe's `source_url` or an earlier suggestion is a duplicate.
3. **Annotate.** `food.Resolver.LocalMatch` maps each ingredient line to a local leaf; a line is *known* when its leaf is used by at least one recipe, else *new*. Per-portion macros are computed from the matched leaves (`PerPortionOfDraft`); `nutrition_complete` is false when a line has no match. FDC and Open Food Facts are never called.
4. **Store.** Up to three suggestions per run go to `recipe_suggestions` (`pending`), their photo saved under `suggestions/<id>`. `grounded` is true when the run used at least one web search. Pending suggestions older than 30 days are deleted at the start of the next run (no scheduler).

**URL guard.** URLs that come from the model are untrusted. `httpfetch.PublicURL` accepts only `http(s)` URLs whose host resolves to public addresses only (loopback, private, link-local and unspecified are blocked), and the importer re-checks every redirect hop (a blocked hop is discarded as `blocked_url`). `PLANTRY_DEV_MODE=1` lifts the loopback block so the e2e fixture site works; there is no fetch fake in the production binary. The image proxy uses the same check through `httpfetch.GuardedClient` (every hop and every dialled address) and returns only a re-encoded JPEG or PNG (`imagestore.Reencode`) with `Content-Security-Policy: sandbox`.

**Daily pool.** "Daily" means the first `/today` open of the day, not a job. `Daily(day)` returns the suggestion assigned to that day (`shown_on`); else assigns the oldest pending one; else starts a daily run. Once the day's suggestion is accepted or rejected, the endpoint answers 204 for the rest of the day, and a failed run silences the day. "Show another" assigns the next pending suggestion (the current one stays pending) or starts a run; on a 202 or 204 it changes nothing. One research call therefore serves about three days.

**Accepting.** There is no server-side recipe creation. The client opens the normal import review pre-filled from the suggestion (draft, matched leaf ids from the annotations, tags plus `explore`), saves through `POST /api/import/resolve` and `POST /api/foods`, then calls accept with the new `food_id`, which copies the photo to the recipe and records the outcome. Reject stores a reason (`too_long`, `ingredients`, `taste`, or none) and deletes the photo. A run's `outcome` follows its suggestions: any accepted → `accepted`; all rejected → `discarded`; otherwise open. Insights reports suggestions, acceptance rate and cost per accepted recipe.

**Explore quota in plans.** `planning.Request.ExploreQuota` (default `plan.explore_per_week`; the wizard toggle `include_new_recipe` maps to `max(setting, 1)` or 0) makes the heuristic place up to N recipes tagged `explore` that were never eaten, newest accept first, and the LLM prompt gets an explore column. It is scored (`score.variety.explore {target, placed}`), not a hard rule.

---

## 6. REST API

All endpoints are under `/api`. Responses are JSON (`Content-Type: application/json`), except the SSE chat stream. Error responses have shape `{"message_key": "error.xxx", "status": 4xx}`. Routes are registered in `backend/internal/transport/http/router.go`.

### 6.1 Conventions

- `GET /api/foods` and `GET /api/ai/conversations` accept `limit` and `offset`; foods also take the filters below.
- A `POST` that creates a resource returns `201 Created` with the full resource.
- `PUT` returns `200 OK` with the full resource.
- `DELETE` returns `204 No Content`, except plate, session and plan deletes, which return the `PlanSnapshot` that restores them.
- Path parameters: `{id}` for numeric IDs. Dates are `YYYY-MM-DD`.
- Query parameters are lowercase snake_case. Read models take an optional `today` (default: the server's local date).
- Timestamps are ISO-8601 UTC.

### 6.2 Endpoint catalogue

#### Health and units

```
GET    /api/health
GET    /api/units
```

#### Foods (leaves and recipes)

```
GET    /api/foods                                   ?search&kind&role&tag&favorite=1&sort=name|last_eaten|created&order
                                                    &max_minutes&not_eaten_weeks&created_within_days&today&limit&offset
POST   /api/foods                                   create (leaf or composed)
GET    /api/foods/macros                            ?ids= batch per-portion macros
GET    /api/foods/lookup                            leaf lookup (OFF / FDC / AI)
POST   /api/foods/resolve                           pick a lookup candidate
GET    /api/foods/{id}
PUT    /api/foods/{id}
DELETE /api/foods/{id}                              409 if in use
GET    /api/foods/{id}/nutrition                    per-portion macros
GET    /api/foods/{id}/scaled?portions=             scaled ingredient list (0 < portions <= 100)
POST   /api/foods/{id}/favorite
PUT    /api/foods/{id}/shop-section                 leaves only
POST   /api/foods/{id}/variant                      create a variant recipe
GET    /api/foods/{id}/variants
GET    /api/foods/{id}/portions
POST   /api/foods/{id}/portions                     upsert a unit → grams
DELETE /api/foods/{id}/portions/{unit}
POST   /api/foods/{id}/sync-portions
POST   /api/foods/{id}/refetch                      re-run the leaf lookup
POST   /api/foods/{id}/image                        upload
DELETE /api/foods/{id}/image
POST   /api/image/fetch-url                         fetch a remote image
GET    /api/photos/search?q=&lang=                  photos of a food from the web; {configured: false} without a search server
```

Recipes carry `last_eaten`, `times_cooked` and `per_portion`; leaves carry `used_in_count` (derived, D16).

#### Plan, plates and cook sessions

```
GET    /api/plan?start&today                        the 7-day window: cells, sessions, days, targets, stats
DELETE /api/plan?from&to[&slot_id]                  clear plates; returns the restoring PlanSnapshot
POST   /api/plan/restore                            write a PlanSnapshot, all or nothing (409 error.plan.cell_occupied)
GET    /api/today?date&today                        verdict, cook, meals, reminders, rate, plan banner

POST   /api/plates                                  create (date, slot, eaters, components)
GET    /api/plates/{id}
PUT    /api/plates/{id}                             date, slot, eaters, note
DELETE /api/plates/{id}                             returns the restoring PlanSnapshot
POST   /api/plates/{id}/components
PUT    /api/plates/{id}/components/{pcId}           change quantity or swap food
DELETE /api/plates/{id}/components/{pcId}
PUT    /api/plates/{id}/feedback                    loved | disliked (+ note)
DELETE /api/plates/{id}/feedback

GET    /api/cook-sessions/{id}
PUT    /api/cook-sessions/{id}                      portions, frozen portions, note
DELETE /api/cook-sessions/{id}                      returns the restoring PlanSnapshot
GET    /api/cook-sessions/{id}/leftover-cells       ?count=
POST   /api/cook-sessions/{id}/leftovers            add leftover plates
```

There is no list-plates endpoint: `GET /api/plates`, `/api/plates/by-date`, `/api/plates/macros`, `/api/nutrition` and `/api/foods/{id}/recent-unit` were removed (the plan view carries that data); `TestLegacyReadRoutesGone` pins it.

```
POST   /api/plan/generate                           start a generation of a window → 202 {run_id}
POST   /api/plan/regenerate                         scope day | plate | side | empty_cells → 202 {run_id}
GET    /api/plan/runs/{id}                          status, stage, counts, issues, score (polled)
POST   /api/plan/accept | /unaccept | /discard      confirm drafts, return rows to draft, delete drafts
POST   /api/plates/{id}/confirm | /unlock           also /api/cook-sessions/{id}/confirm | /unlock
GET    /api/plan/replan/preview?from&to[&none=…]    what a re-plan would touch
POST   /api/plan/replan                             remove, settle batches, optionally regenerate → {removed, run_id}
```

#### Shopping

```
GET    /api/shopping-list                           ?from&to&today — sections in walk order; default range: the anchored window's
```

#### Presets

```
GET    /api/presets
GET    /api/presets/known-tags
POST   /api/presets
POST   /api/presets/copy-week                       copy a window's plates; returns created ids and what undoes it
GET    /api/presets/{id}
PUT    /api/presets/{id}
PATCH  /api/presets/{id}
DELETE /api/presets/{id}
POST   /api/presets/{id}/duplicate
POST   /api/presets/{id}/apply                      builds a snapshot and applies it (decide-all-then-write)
```

#### Profile and settings

```
GET    /api/profile                                 read singleton
PUT    /api/profile                                 update (targets, restrictions, system_prompt, locale, diet, household portions)
GET    /api/profile/restriction-allergens?chip=     allergen codes each restriction chip names, for unsaved chips

GET    /api/settings/slots                          time slots
POST   /api/settings/slots                          create
PUT    /api/settings/slots/{id}                     update
DELETE /api/settings/slots/{id}                     delete (409 if used by plates)
GET    /api/settings                                all keys with value and source (db / env / default)
PUT    /api/settings/{key}                          body: {value} — DB override
DELETE /api/settings/{key}                          remove the override
GET    /api/settings/system                         read-only runtime info: port, paths, log level, version, cipher_available
GET    /api/settings/ai                             read current AI config: {enabled, provider, model}
POST   /api/settings/ai/models                      provider model list (key in body)
```

Keys live in the registry in `domain/settings/specs.go`; `docs/dev/backend/settings.md` lists them. AI provider, model and API key resolve DB → `PLANTRY_AI_*` env var → default at request time, so no restart is needed.

#### Availability and setup

```
GET    /api/availability?from=&to=                  resolved cells (plan / routine / none) and their source
GET    /api/availability/defaults                   weekday × slot defaults
PUT    /api/availability/defaults                   replace the defaults
PUT    /api/availability/{date}/{slotId}            override one cell (none on a cell with a plate: 409 unless remove_plate)
DELETE /api/availability/{date}/{slotId}            clear the override

GET    /api/setup                                   {completed, recipe_count, recipe_target}
POST   /api/setup/complete                          mark setup done
```

#### AI

```
POST   /api/ai/chat                                 SSE stream (rate-limited, default 10 req/min per IP); optional focus {date, slot_id?}: the meal or day the assistant was opened from
                                                    body: {conversation_id?, message, today?, start}
                                                    (start = window start, a shopping day; 400 error.plan.invalid_start; missing start 400 error.invalid_body; bad date 400 error.ai.invalid_date)
POST   /api/ai/changes/{id}/undo                    put one agent change back → {plate_ids, session_ids}
                                                    (409 error.ai.change_undone / error.ai.change_stale / error.ai.change_confirmed)
GET    /api/ai/conversations                        list (limit, offset)
GET    /api/ai/conversations/{id}                   full history
DELETE /api/ai/conversations/{id}                   delete
GET    /api/ai/debug/system-prompt?start&today[&focus_date&focus_slot]  only with PLANTRY_DEV_MODE
```

#### Import

```
POST   /api/discovery                                 body: {mode: daily|explore|known, cuisine?, focus?} → 202 {run_id}; 409 running
GET    /api/discovery/runs/{id}                      status, suggestion_ids, discarded counts, error_key
GET    /api/discovery/daily?date=                    200 {suggestion} | 202 {run_id} | 204 (silent)
POST   /api/discovery/daily/another                  body: {date}; same answers as daily
GET    /api/discovery/suggestions                    ?status=pending|accepted|rejected&run_id=
POST   /api/discovery/suggestions/{id}/accept        body: {food_id}
POST   /api/discovery/suggestions/{id}/reject        body: {reason?}
POST   /api/import/extract                          body: {url} → draft recipe JSON
POST   /api/import/resolve                          body: {draft} → resolved recipe ready to save
GET    /api/import/lookup                           resolve one ingredient line
```

#### Images (static)

```
GET    /images/{category}/{id}.jpg                  the stored image (long edge at most 1200 px)
       ?w=160|480|800                               a smaller copy, made on first use and kept in .sizes/ (a cache, not exported)
       ?v=<version>                                 cached for good by the browser; without it, checked on each use
```

### 6.3 Error key catalogue

Error keys live in `frontend/src/lib/locales/{en,de}.json` under the `error.` namespace. Sample:

```
error.invalid_body
error.invalid_id
error.not_found
error.server
error.food.invalid_shop_section
error.food.shop_section_leaf_only
error.plan.invalid_start
error.plan.cell_occupied
error.plate.cell_occupied
error.plate.cell_unavailable
error.availability.cell_has_plate
error.feedback.invalid_status
error.import.fetch_failed
error.import.no_recipe
error.import.llm_failed
error.discovery.running
error.discovery.invalid_output
error.ai.provider_missing
error.ai.rate_limit_exceeded
error.profile.invalid_macros
```

---

## 7. AI Agent Architecture

### 7.1 Tool schema (domain-defined)

```
read:    find_foods(roles, kinds, ids, no_cook, diet, tags, search, max_kcal, min_protein, sort, limit),
         list_slots, get_profile,
         get_plan(from?, to?)              -- cells, sessions, plates, issues and the evaluation in one call
         list_presets, get_preset
write:   apply_changes(ops[], dry_run)     -- add, swap, set_quantity, remove, create_plate, delete_plate,
                                              set_portions, set_eaters, set_availability in one transaction
presets: create_preset_from_plates, update_preset, delete_preset, apply_preset
plan:    confirm, unlock, regenerate
planner: evaluate_plan, submit_plan        -- the plan generator's own tools (planning package)
profile: record_preference(key, value)     -- never likes/dislikes (enforced in code)
```

Tools live in `domain/agent` (`tools.go`, `preset_tools.go`, `plan_tools.go`), each with a JSON schema and a handler. Plate and preset tools call `plate.Service` and the preset service, never SQL; there is no week id, only dates and cells. Anthropic rejects top-level `anyOf`/`oneOf`/`allOf` in tool schemas, so schemas avoid them (a test guards it) and "one of these ids" is validated in the handler. `ToolSet.Execute` sets the `agent` actor and the run's id on ctx, so the plate events record who changed what. `copy_week` is gone; `regenerate` calls the generation service.

**Draft guard (D5-D7).** The agent changes drafts only. Under the `agent` actor, `plate.Service` fails any write that would change or delete a confirmed plate or cook session (or a draft linked to a confirmed session) with `error.plan.row_confirmed` before it writes anything; the error names the rows so the model can tell the user. Writes before today fail with `error.ai.past_date` (`guardDate`/`guardPlateDate`). `confirm` and `unlock` are not guarded: `unlock` is the gate, and it is **two-phase**. The first call only previews the closure of confirmed rows (`plate.Service.BatchClosure`, read-only) and answers `409 error.ai.unlock_needs_user`; the loop emits an `unlock_request` event. Only a later user turn (same conversation, same closure, within 30 minutes, single use) lets a repeated call unlock; the pending previews live in memory, so a restart makes the model preview again.

**Changes and undo (D13).** `ToolSet.Execute` returns a `Change` for every plan-writing call and stores it in `ai_changes`: the line text key and params, the chat run (plus a regenerate run the call waited for), the dates, plate and session ids, and the first and last plate-event ids. `POST /api/ai/changes/{id}/undo` puts the rows back (as `user`) unless any foreign event touched them since (`change_stale`) or it was undone already (`change_undone`), or when a plate or session of it is confirmed now (409 `error.ai.change_confirmed`; the read side carries `undo_blocked: "confirmed"`, a `confirm` change is exempt).

### 7.2 Tool loop

```
loop:
    response = llm.Complete(req with current messages)
    if response.Finish == "stop":
        emit assistant final; break
    for call in response.Message.ToolCalls:
        result = tools[call.Name](call.Input)
        emit tool_call, tool_result events
        append tool result to messages
        if the call wrote the plan (a change, recorded in ai_changes):
            emit change event (line + Undo; the frontend refreshes the plan)
        if the call was an unlock preview:
            emit unlock_request event (rows to confirm)
    iterations++
    if iterations > MaxIterations (20): emit error.ai.iterations_exceeded; break
```

SSE event types (`llm/events.go`): `conversation_ready`, `message_start`, the model stream (`assistant_delta`, `tool_call_start` / `tool_call_delta`), loop-side `tool_exec_start`, `tool_exec_end`, `tool_result`, `change`, `unlock_request`, and the terminal `done` / `error`. All emissions go through the SSE helper; the frontend listens and patches local state. `regenerate` waits for its run (`planning.Service.Await`, D8), so its change line reports the outcome.

### 7.3 System prompt composition

Built on every turn (prompt `v6`):

1. Plantry role description (static).
2. User profile (targets, restrictions).
3. Today and the window (`start`), with a compact plan summary (`planning.RenderPlanSummary`) and the board issues (`planning.BoardIssues`, shared with the board and `get_plan`).
4. The household's notes (`system_prompt`), quoted line by line; they give way when the prompt is full.
5. Tool usage rules, including unlock and regenerate.

Capped at 4k tokens. Rebuild every turn (cheap; keeps context fresh).

---

## 8. Frontend Architecture

### 8.1 Directory layout

Routes, component directories and the data layer are described in full in `docs/dev/frontend.md`. In short:

```text
frontend/src/
├── main.tsx          # ErrorBoundary > ThemeProvider > QueryClientProvider > RouterProvider
├── router.ts         # createRouter from the generated routeTree.gen.ts
├── index.css         # design tokens (see DESIGN.md)
├── routes/           # TanStack Router file-based routes (validate search params, mount a page)
├── components/       # by feature: shell, today, plan, batch, shop, cook, recipes, ingredients, import, discovery,
│                     #   availability, setup, settings, assistant, command, images, editorial, ui (shadcn)
├── lib/
│   ├── api/          # one typed fetch module per resource; all calls go through apiFetch (client.ts)
│   ├── queries/      # TanStack Query hooks and the key factories (keys.ts)
│   ├── stores/       # the assistant stream store (no store library)
│   ├── plan/         # view models and pure helpers: board, today, keynav, batch-colours, format
│   ├── recipes/      # library URL params <-> list params
│   ├── cook/         # timer detection in step text
│   ├── domain/       # nutrition and unit helpers, chat event parsing
│   ├── schemas/      # zod schemas for forms
│   ├── i18n/         # react-i18next init, en.json, de.json
│   └── dates.ts      # todayISO, shiftYMD
└── test/             # fixtures, renderWithRouter, token tests
```

### 8.2 State philosophy — three buckets, strict boundaries

**Server state** lives in TanStack Query. No exceptions. Anything that came from the API or will be written to it (foods, plates, sessions, the plan and today read models, the shopping list, settings, profile, AI conversations) is a Query or Mutation. Cache keys are centralized in `lib/queries/keys.ts` so two hooks never drift apart.

**Client state** is small. The only external store is the assistant one (no store library): `lib/stores/assistant-stream.ts` (the streaming AI message, applied changes and the pending unlock request). Other UI state is local component state, URL search params (plan window, open cell, library filters) or `localStorage` (shopping ticks, the recipe onboarding flag, the collapsed side nav).

**Derived state** is computed inline with `useMemo` or via the query `select` option. View models such as `buildBoard(plan, i18n)` (`lib/plan/board.ts`) and the Today model (`lib/plan/today.ts`) are pure functions of the read models. No reactive libraries, no signals, no global event bus.

A new `useState` holding anything fetched from the API is wrong, and so is a new external store that mirrors server data.

### 8.3 TanStack Query patterns

**Read models.** The planning screens read server-composed views instead of assembling plates client-side:

- `usePlan(start?)` calls `GET /api/plan`: the window's cells, batches and day stats. Without `start` the server opens the anchored window. Key: `planKeys.window(start)`.
- `useToday(date)` calls `GET /api/today` for one date; the client sends its own date (`todayISO` in `lib/dates.ts`). Key: `todayKeys.date(date)`.
- `useShoppingList(range?)` calls `GET /api/shopping-list`. Key: `shoppingKeys.list(range)`.

**Query keys** come from the factories in `keys.ts` (`foodKeys`, `slotKeys`, `planKeys`, `todayKeys`, `sessionKeys`, `shoppingKeys`, `availabilityKeys`, `presetKeys`, `profileKeys`, `settingsKeys`, `setupKeys`, `aiKeys`, `importKeys`, `unitKeys`). The hierarchies are intentional: invalidating a parent drops its children (for example `sessionKeys.detail(id)` also drops its leftover-cell lists).

**Mutations own their cache and error handling.** Each `useMutation` hook runs its own `invalidateQueries` in `onSuccess` and `toastError` in `onError`; call sites just call `mutate()`. Every mutation that changes the plan calls `invalidatePlanViews(qc)` (`lib/queries/plan.ts`), which invalidates `planKeys.all`, `todayKeys.all` and `shoppingKeys.all` together. Returning that promise from `onSuccess` keeps the mutation pending until the active views have refetched. Plate edits use no optimistic cache patches: the server returns the truth and the views refetch. Only settings, profile and availability defaults patch the cache optimistically (`onMutate`, rolled back on error).

**Undo.** Removing mutations return the removed snapshot (`{removed}`); Undo sends it to `POST /api/plan/restore`.

- `useUndoToast()` returns `offer(message, undo)`, the one toast every undoable action shares: it shows the message for 6 s with an Undo action that runs `undo` once.
- `useUndoableRemoval()` returns `offerUndo(res, verb)` for `{removed}` responses (`plate_removed`, `batch_removed`, `plan_cleared`); Undo calls `useRestorePlan`. An empty snapshot offers nothing.

**AI streaming.** `useAssistantStream` (`lib/queries/ai.ts`) owns the SSE reader and feeds the assistant-stream store; on a `change` event it calls `invalidatePlanViews`.

### 8.4 Nutrition math on the frontend

The API is the single source of truth. `lib/domain/nutrition.ts` is a pure TypeScript mirror for live previews (for example macros while editing a recipe before save). It stays in lock-step with the Go calculator through a shared fixture: the Vitest test reads `lib/domain/testdata/nutrition-cases.json`.

### 8.5 Routes and flows

File-based routes with typed params (`$id`) and validated search params:

| Route                                               | Purpose                                                             |
| --------------------------------------------------- | ------------------------------------------------------------------- |
| `/`                                                 | Redirects to `/setup` until setup is completed, else to `/today`    |
| `/today`                                            | Today: verdict, cook or leftover card, meals, reminders, week strip |
| `/plan`                                             | The plan board; `?start`, `?cell=date\|slot`, `?day`, `?run` (the generation it follows) |
| `/plan/new`                                         | The plan wizard (dialog from 768 px, page on phones); `?start`      |
| `/shop`                                             | Shopping list by store section; `?from&to`                          |
| `/recipes`                                          | Recipe library; filters are search params; `?add=url` opens import  |
| `/recipes/new`, `/recipes/$id`, `/recipes/$id/edit` | Create, detail (scaling, cook history) and edit                     |
| `/recipes/ingredients` (+ `new`, `$id/edit`)        | Ingredient table and ingredient editor                              |
| `/cook/$sessionId`, `/recipes/$id/cook`             | Cook mode for a planned batch, or for a recipe without a plan       |
| `/setup`                                            | First-run setup wizard                                              |
| `/settings`, `/settings/$section`                   | Household, meals, cooking, assistant, system                        |

`/setup` and cook mode render without the app shell. Unknown paths render the root not-found page with a link to Today.

### 8.6 Forms

Every form uses `react-hook-form` with a `zod` resolver; schemas live in `lib/schemas/` and mirror the API payload. Server errors carry a message key and are shown through i18n, inline where a field is known and otherwise as a toast.

### 8.7 Drag-and-drop

The plan `Board` uses `dnd-kit` (mouse and touch sensors): dragging a plate to an empty cell moves it (`useUpdatePlate`); holding Ctrl/⌘ at drag start copies it as a fresh meal through `restore`. Drops onto No plate or occupied cells are refused with a toast before any request. Keyboard users get the same moves through the plate sheet and board key navigation (`lib/plan/keynav.ts`).

### 8.8 Barcode scanning

`BarcodeScannerModal` (`components/ingredients/`) uses the `barcode-detector` package, a `BarcodeDetector` implementation that works across browsers.

### 8.9 Accessibility

- shadcn/ui (Radix) primitives ship with correct ARIA.
- Every interactive element is keyboard-reachable; focus rings stay visible.
- Colour contrast meets WCAG AA on both themes; `src/test/tokens.test.ts` checks the token pairs.
- The plan board is keyboard-navigable (`ShortcutsDialog` lists the keys).

---

## 9. Cross-Cutting Concerns

### 9.1 Errors

All domain errors are sentinel values:

```go
var (
    ErrNotFound          = errors.New("not found")
    ErrDuplicateName     = errors.New("duplicate name")
    ErrInUse             = errors.New("in use")
    ErrInvalidRole       = errors.New("invalid role")
    ...
)
```

Handlers map them via a single `errormap.go` function:

```go
func toHTTP(err error) (status int, messageKey string) {
    switch {
    case errors.Is(err, ErrNotFound):
        return 404, "error.not_found"
    case errors.Is(err, ErrDuplicateName):
        return 409, "error.ingredient.duplicate_name"
    ...
    default:
        return 500, "error.server"
    }
}
```

No string matching on error messages we own.

### 9.2 Transactions

Every multi-row mutation runs in one transaction through the unit of work (`domain.Transactor.InTx`, implemented by `sqlite.TxRunner`):

- Create or update a recipe (food + components + instructions + tags)
- Every `plate.Service` mutation: plates, components, cook sessions and their events
- Apply or copy a preset (`plate.Service.Apply`)
- Delete cascade (FK handles the rest)

Repositories take no transaction argument: inside `InTx` the transaction travels in the ctx and every repository call joins it. A nested `InTx` joins the outer one (no savepoints).

### 9.3 Logging

`log/slog` JSON handler. Request middleware logs method, path, status, duration, and a request ID. Error logs include stack info for unexpected errors only.

### 9.4 Auth

None. Plantry is a single-user app on a trusted LAN; there is no login, session or password gate. Put it behind a reverse proxy with auth if it must be reachable from outside the LAN.

### 9.5 Rate limiting

Token bucket on the LLM chat endpoint (default 10 req/min per IP) to prevent runaway costs. Configurable via env.

### 9.6 Observability

- `/api/health` returns `{status, version, db_ok}`.
- Request logs via slog.
- AI run log: every LLM call is recorded in `ai_runs` / `ai_run_steps` (kind, status, model, prompt version, tokens, per-call steps). Schema and example queries: `docs/dev/backend/ai-run-log.md`.
- Optional Prometheus endpoint `/metrics` gated by env flag (deferred past v1 unless trivial).

### 9.7 i18n

- `react-i18next`, two locale files (en, de).
- Every `message_key` in the API must exist in both.
- Go constants generated from `en.json` to catch typos at compile time.
- `name_key` pattern for time slots (`slot.breakfast`, etc.).

### 9.8 Testing strategy

| Layer              | Tool            | Scope                                                  |
| ------------------ | --------------- | ------------------------------------------------------ |
| Domain services    | `testing`       | Pure logic, no DB                                      |
| Pure calculators   | `testing`       | Table-driven, every edge case                          |
| SQLite adapters    | `testing` + in-memory DB | Migration round-trip, FTS triggers, constraints |
| HTTP handlers      | `httptest`      | Status codes, message keys, happy + error paths        |
| LLM adapters       | `testing` + httptest fake upstream | Wire format, tool call parsing          |
| Frontend pure      | Vitest          | Nutrition calc, unit conversions, SSE parser           |
| React components   | Vitest + React Testing Library | Critical components (PlateSheet, BatchSection) |
| React hooks        | Vitest + `@testing-library/react` | Query hooks, mutation invalidation and undo paths |
| End-to-end         | Playwright      | Every user-facing feature, per phase                   |

Rule: no feature ships without at least one domain test, one adapter test (if it touches adapters), and one e2e test.

---

## 10. Operational Model

- Single Docker container, single SQLite file, single images directory.
- Users deploy with `docker-compose up`; persistent volume mounted at `/data`.
- Upgrades: pull new image, restart — goose runs pending migrations on startup.
- Backup: `plantry backup -out <file>` (also `docker compose exec plantry plantry backup …`) takes a consistent snapshot with `VACUUM INTO` while the server runs, writes it mode 0600, refuses an existing target, removes a half-written file on failure and copies `secret.key` beside it (without that key the stored API keys cannot be decrypted). Restore: stop, put the file at `DB_PATH` and the key at `secret.key`, delete the old `-wal` and `-shm`, start; pending migrations run on start, so a backup from an older version restores into a newer one. A Phase 2 database is a committed fixture of the migrate test.
- No blue-green, no rollback tooling; SQLite backup is the recovery story.
- Minimum hardware: Raspberry Pi 3 B+ (1 GB RAM). Target memory footprint under 128 MB resident.

---

## 11. What's explicitly NOT in the architecture

- Event sourcing (overkill for a single-user planner).
- CQRS (same).
- GraphQL (REST is sufficient and cheaper to test).
- WebSockets (SSE is enough for one-directional streaming).
- Multi-user / roles / RBAC (one household, no login).
- Offline-first sync / CRDTs (one client, one server, LAN-local).
- Feature flags (ship features directly via phases).
- Pantry tracking (deliberate omission; without physical sync, it's noise).
- Per-ingredient swap overrides (replaced by plate-level component swaps and variant components).
