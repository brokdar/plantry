# Review instructions
Review-only rules for every reviewer of a Plantry change: the `pr-reviewer` agent, `/code-review` and Anthropic's Code Review. A violation of a rule in `CLAUDE.md`, `backend/CLAUDE.md` or `frontend/CLAUDE.md` is a finding.

Plantry is a single-user, LAN-only, self-hosted app: one Go binary, one SQLite file, no auth by design. A reviewer's job is to find what breaks the household's data or plan, or what the checks cannot see.

## What to read
1. The diff, the PR body (Why, What changed, Notes) and `gh pr checks <n>` (CI is the test record).
2. For each changed file the code around it: callers, the tests that cover it, and the reference for its area. You get only the diff, so open it yourself: `docs/dev/backend/<area>.md` (settings, availability, plates, planning, assistant, ai-run-log, discovery-import, chef, operations, architecture, sqlite, conventions), `docs/dev/frontend.md`, `docs/dev/testing.md`, `docs/dev/secrets.md`.
3. Never run `scripts/check.sh`, `go test -race`, e2e or a whole suite (the author ran them, CI repeats them). A targeted `go test ./pkg -run X` or `grep` to confirm a finding is fine. Never check out a branch in the main checkout (docs/factory/known-issues/KI-2).

## Important: a bug or rule break to fix before merging; everything else is Nit at most

**Data and integrity** (`docs/dev/backend/architecture.md`, `plates.md`, `sqlite.md`)
- A migration that can lose or corrupt data: dropping a table with cascading foreign keys instead of the safe rebuild, a non-backward-compatible schema change, a wrong goose number or no migration test.
- A plate, component or cook session written outside `plate.Service`; a multi-write operation outside one `InTx`; a result that ignores that a nested `InTx` has no savepoints.
- Undo that does not restore what the change removed (`PlanSnapshot`, revert token), or a change that cannot be undone and says nothing.
- A broken invariant: a cell holds at most one plate, a plate at most one main, the hard rules H1-H9. The H9 safety floor follows the normal target, never a light, hearty or shifted one.
- SQLite misuse: a bare `_` on `db.Exec`, `tx.Commit`, `rows.Scan` or `rows.Err()`; a missing `defer tx.Rollback()`; unsanitized FTS5 input; raw SQL outside `queries/*.sql`.

**Build and architecture**
- CGO or an architecture-specific dependency (amd64, arm64, arm/v7; `mattn/go-sqlite3` is never allowed).
- A layer break (`transport → domain ← adapters`), or a service that takes a concrete type instead of a repo interface.
- An unchecked secret path: API keys stored unencrypted, `secret.key` or a key in a log, debug endpoints outside `DEV_MODE`, a fetch that skips the URL guard (`docs/dev/backend/operations.md`, `conventions.md`).

**Planner and chat agent** (`docs/dev/backend/planning.md`, `assistant.md`, `ai-run-log.md`)
- Code owns the facts, the model owns the language: a number, date, rule or refusal that a prompt now asks the model to compute or remember.
- A prompt or tool-schema change that makes a prompt longer without removing something, or that changes behavior without bumping its version (planner `pNN`, chat `vNN`, heuristic `hNN`).
- A user-facing string with internal words (band, floor, cap, soft, session, draft, ISO dates): notes pass through the kitchen-words rewrite and a test pins the word list.
- A tool that reports a partial or refused change as done, saved as unsaved, or hides a rule conflict from the model.
- An eval or lint change that bends the check to make a result pass (whoever optimizes the product never edits the checks).
- A `Test-change:` trailer whose reason does not hold, or a behaviour change without the matching spec change (docs/factory/CORRECTNESS.md).

**Tests** (`docs/dev/testing.md`)
- A test that cannot fail for the bug it names (asserts the mock, a constant it just set, or nothing about the change), or a deleted or weakened assertion without a reason.
- A flaky-test "fix" that hides the flake: a retry, skip, longer timeout, sleep, looser assertion, or a wait for the wrong condition; or one without repetition evidence.
- A slow-test pattern from `docs/dev/testing.md`: an own SQLite DSN, `-count=1`, `time.Sleep` for a clock, a fixture rebuilt per test, a serial Playwright project; or a raised timeout instead of a fixed cause.
- A claim in the PR body that the diff does not support ("done", "all callers updated", "no behavior change").

**Frontend** (`docs/dev/frontend.md`)
- Server data mirrored in client state; a `useMutation` whose call sites own invalidation or `toastError`; a plan mutation that skips `invalidatePlanViews`; an Undo built per screen.
- A hardcoded user-visible string (en and de keys, units included), a hand-edited `routeTree.gen.ts`, or a bypass of the Plan or Today read models.
- An e2e spec that uses `waitForTimeout`, `waitForURL` after a submit, a literal `localhost:8080`, an unpinned `chooser` or the `?assistant=1` start; real generation or AI state outside its project.

**Stray artifacts:** screenshots, scratch docs, plan or loop files (`plan.md`, `*-report.md`), `.claude/settings.local.json`, `*.db-shm`, `*.db-wal`, paid-run data, built `webui/files` assets, secrets.

## Nit, pre-existing, cap
- Nit at most: naming, comments, a stale sentence in a `CLAUDE.md` or `docs/dev` file that the diff made wrong, a missing edge-case test for a path that already has tests, an avoidable allocation off the hot path, structure that works but reads harder than needed. Report at most five; keep those that change what a future author does.
- Pre-existing (a bug the diff only touches or sits next to): at most three per review, only when it would corrupt data or mislead the user. Never block on it.

## Do not report
- Anything `scripts/check.sh` or CI enforces: `golangci-lint`, `go mod tidy`, `deadcode`, `check-sqlc-usage.sh`, eslint, typecheck, knip, `check-legacy.sh`, i18n key-parity and token tests, formatting, `check-spec-backlog.sh`, `check-pr-body.py`, `bun audit`, `govulncheck`, and whether a weakened test has a `Test-change:` trailer (judge only whether its reason holds).
- Generated or vendored files: `sqlcgen/`, `routeTree.gen.ts`, `components/ui/**`, lockfiles.
- Missing auth, HTTPS, CSRF or multi-tenant scoping: single-user and LAN-only on purpose.
- Style the author may choose either way, speculation ("might", "could", "consider"; a finding needs a concrete input or state that goes wrong), and anything settled in an earlier round of the same PR unless the fix is wrong.

## How to write a finding
- One issue per finding, anchored to `file:line`. Three parts, one sentence each: what is wrong; how it fails (a concrete input or state and the damage); the fix (the smallest change).
- Behavior claims need a `file:line` citation, not an inference from a name. No praise, no restating the diff, no questions unless the answer decides the finding.
- Try each candidate before posting; one yes drops it: a caller, guard, transaction or type already prevents it; an existing test covers it; it is a Do-not-report item; the diff did not introduce it (then Pre-existing or dropped). A finding that cannot name its failing case is dropped, not downgraded.
- Summary: one verdict line: `No Important findings` or `N Important, M Nit`. Then the findings, Important first, then one line on what was checked and not. No more than ten lines besides the findings.
