# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

# Plantry

Self-hosted weekly meal planner. Single Go binary embeds React SPA, serves from one SQLite file. Must cross-compile to ARM (no CGO); the release image is `linux/amd64`, `linux/arm64` and `linux/arm/v7`. `plantry backup -out <file>` is the supported backup (see `README.md`).

- **Backend detail:** see [`backend/CLAUDE.md`](backend/CLAUDE.md)
- **Deployment context:** single-user, LAN-only — no auth required or expected.
- **Correctness and who approves:** [`docs/factory/CORRECTNESS.md`](docs/factory/CORRECTNESS.md) (oracles per area; weakened tests need a `Test-change:` trailer; a `fix/*` branch proves its fix; the owner approves only the `.github/CODEOWNERS` paths).
- **Live signal:** `python3 -I scripts/live-signal.py pull` says what is new on the hosted instance (GET only; its output is private and never goes into the repo, an issue or a PR). Mark a bug with `set <fingerprint> fixed --commit <sha>` when its fix merges.
- **Before a fix:** search [`docs/factory/known-issues/`](docs/factory/known-issues/) and follow a matching note instead of a new workaround.

## Commands

Backend and frontend commands live in [`backend/CLAUDE.md`](backend/CLAUDE.md) and [`frontend/CLAUDE.md`](frontend/CLAUDE.md).

### Docker

```bash
docker compose up --build             # build + run (port 8080)
```

### Merge gate (repo root)

```bash
E2E_LANE=N scripts/gate.sh --fast [specs]  # T1, per fix batch (~1 min)
# T2 runs in CI on every PR push (required before merge); locally only with
GATE_FULL_REASON="<why>" E2E_LANE=N scripts/gate.sh  # flake or data-race chase, CI down
```

T1 runs the cheap checks first (the list is in the `scripts/gate.sh` header), so a slip fails in seconds, then `go test` of the changed Go packages (test cache on), `vitest related` for changed frontend files and only the named e2e specs; on a `fix/*` branch it also proves the fix (`test-integrity -fails-before`). Content that already passed exits at once; every run is logged and `python3 -I scripts/gate-stats.py` reports runs, failures, flakes and repeats per PR. Logs go to `/tmp/plantry-gate-<lane>-*`. Skip parts with `GATE_SKIP_BACKEND=1`, `GATE_SKIP_FRONTEND=1`, `GATE_SKIP_E2E=1`. `E2E_LANE` (1-9) gives each worktree its own ports and DBs so several can run e2e at once (see `frontend/playwright.config.ts`); never use lane 0 (port 8080/5173) from a worktree. Prefix every e2e run with it: `E2E_LANE=N bun run e2e -- <specs>`.

**Disk limits.** `scripts/disk-guard.sh` runs first in the gate: it fails when `/` or `/mnt/c` (the WSL vhdx) has under 30 GB free (`DISK_MIN_FREE_GB`), runs `go clean -cache` when the Go cache passes 20 GB (`GOCACHE_MAX_GB`), and fails when `~/.local/share/plantry-dev` plus the Go cache pass 60 GB (`DEV_DATA_MAX_GB`). The gate builds with `-trimpath`, so worktrees share cache entries. One worktree per live task, removed (`git worktree remove`, `git worktree prune`) when its PR merges. Paid-run data in `~/.local/share/plantry-dev/loop` can be packed for archiving with `python3 -I m3/dbpack.py pack <series>`; `run.py` rescore and replay read packed series directly through temporary copies and never unpack or re-pack them, and replay output stays raw (about 0.7 GB per dev replay), so delete or pack replay series you no longer need. `go clean -cache` is safe anytime.

### Test speed contract

Verification speed is iteration speed. These rules hold for every change and every agent; `scripts/gate.sh`, CI and the `test-hygiene` hook enforce them.

**Which tests when.**

| Tier | When | What |
|---|---|---|
| T0 | every edit | `go test ./<pkg> -run '<Test>'` (no race, cache on); `bunx vitest related --run <files>` |
| T1 | each fix batch / commit handed back | `scripts/gate.sh --fast [specs you touched]` |
| T2 | every push of a PR, in CI (required before merge) | the CI workflows; locally only `GATE_FULL_REASON="<why>" scripts/gate.sh` |

Never run `go test -count=1` (it switches off the test cache, which is what runs only the affected packages) or `go test -race` without `-run` outside the gate; only to chase a flake or a data race. Never run a whole suite by hand (`go test ./...`, `vitest run` or e2e without files or specs): the `test-hygiene` hook blocks it unless `GATE_FULL_REASON="<why>"` prefixes the command.

**Run each check once.** The implementer runs T0 and T1; CI runs T2. The orchestrator, reviewers and fixers never re-run a test the implementer or CI already ran on the same content: `scripts/gate.sh --fast` on content that passed exits at once, and CI's result is `gh pr checks <n>`. A fixer runs only the tests of what it changed. Goals (`scripts/gate-stats.py`): no local T2, no repeats, fewer failed runs and minutes per PR.

**Flaky tests and red checks are fixed now, never retried or deferred.** A flaky test or check (it failed and passed on the same content: the gate prints `FLAKY`, Playwright reports `flaky` in CI, or a CI job is green only on another attempt), and any check that is red for a reason your change did not cause (a stale budget baseline, a broken main), is a bug of the first rank: it slows every other agent. `health.yml` opens an issue when main goes red and when its weekly 3x hunt finds a flaky test. The agent that sees it stops and starts the fix at once in its own `fix/*` worktree (the orchestrator spawns it immediately), finds the root cause, and proves the fix by repetition (`go test ./<pkg> -run <Test> -count=50`, `bun run e2e -- <spec> --repeat-each=30`) with a `Regression-test: none — flaky: <test>, <N> runs pass` trailer when no deterministic test can reproduce it. Never: re-run the gate or CI (`gh run rerun` is blocked, a CI re-run fails), add or raise a retry (blocked), `t.Skip` or `.skip` it, raise a timeout, add a sleep, or note it for later. A recurring cause gets a note in `docs/factory/known-issues/`.

**Slow tests and timeouts.** When a test or CI step is slow or times out, never raise the timeout or a budget first: profile (`go test -run X -cpuprofile cpu.out ./pkg`, `go tool pprof -top`, or the per-test times in the gate log), find the cause, fix it. Timeouts are tripwires for hangs and are frozen in `test-budget.json`; a change needs `reasons["timeouts:<file>"]`.

**Time budgets (`test-budget.json`, `scripts/test-budget.py`).** Tests may get slower only in proportion to the tests added: per Go package (CPU seconds of its test binary, no race), the race tier, vitest and e2e, `allowed = budget x (1 + tolerance) + new tests x budget / tests`. Anything over fails T2 and CI. A baseline the package has grown past by half its tests (and at least 5) is stale and fails until that PR sets the measured value, so entries follow their package and never drift into noise. Past it only with a higher budget in the same PR and a reason under `reasons` saying why it costs this much and why it cannot be faster (CI checks the reason against `origin/main`, and the PR's Notes name it). A leaf test over `single_test_max_s` fails unless it calls `testhelper.Slow(t, reason)` (skipped under `-short`, so the race tier leaves it out; the no-race pass runs it) and is listed under `slow_tests`. `--write` lowers beaten budgets (the ratchet) and never raises one; run it when a PR makes tests faster. CI (GitHub's 4-vCPU runner) is the reference machine: a test that is fast on 28 local cores can be 10x slower there, so budgets count CPU, not wall. The gate runs each test binary with `GOMAXPROCS=4` (CI's size; fewer idle scheduler threads to spin) and probes the machine speed during the run (`scripts/cpu-exec.py` with `CALIB_BIN`, in CI too: a 0.4 CPU-s allocation probe every 4 s from the 2nd second, the median counts, not the best, which is a moment the tests never saw; a binary that ends sooner is probed once afterwards if it used over 1 CPU-s), so a package's CPU is scaled by the speed under the load it ran in, not the quieter one at the end of the run (CI's runners are four CPU generations and every vCPU is a hyperthread: the same binary costs 6 to 11 CPU-s in isolation and up to 1.8x that beside parallel binaries). Binaries that use 1 CPU-s or less take the run's typical speed (the median of the probed ones). `probe_s` is the probe's reading under that load, `calib_s` the idle machine's, for vitest and e2e. The single-test check divides each leaf's elapsed time by that package's measured slowdown (never below 1), so a loaded machine does not fail a CPU-bound test but a test that waits (channel, I/O) still counts in full; with no calibration it is the raw wall time against 30 s.

**Anti-patterns** (each once cost minutes of gate time):
- A fixture rebuilt in every test or subtest: build it once per process and copy the database (`testhelper.SnapshotDB` / `NewTestDBFrom`; the agent week fixture does).
- An own SQLite DSN in a test: use `testhelper.NewTestDB`, `DSN` or `DSNWith` (fsync off; planning went from 50 s to 8 s).
- A scenario sweep in a unit test, or one run serially: run it once, in parallel (`eval.Config.Parallel`), and give a golden test the fewest scenarios that cover its format.
- A full re-evaluation with options inside a candidate loop: candidate checks use `evaluateWith(..., noOptions)`; a per-call reload of the plan state (the `Builder` memo covers it) or of the same SQL (the statement cache covers it).
- `time.Sleep` to wait for a clock: set the stored time instead.
- A serial Playwright project at the end of the run: give the specs their own server and data (global-settings has its own) instead of serializing them.
- Polling a background job in a loop: the background task notifies when it ends.

## Secrets

No key, token, password, private key, `secret.key`, `.env` or credential-carrying DB may land in any branch, commit, tag, commit message, ref name or PR/issue text of this public repo.

**Design.** Secrets are caught by scanners, never by guessing intent from command text. Local layers stop every *accidental* route (a key in a file, a message, a PR body, a stash or odd ref pushed); a determined local actor can always get past a local hook, so the server side decides: **GitHub push protection** (no local actor can switch it off), the CI scan from `main` (CI runs after the push, so it detects, it cannot keep a secret out), and the ruleset (code-owner review for every secret-prevention file, required checks). **Preventive** (before anything leaves the machine): 1, 2, 5, 6 and push protection. **Detective:** 3, 4.

1. **Pre-commit and commit-msg (prek):** gitleaks over the staged diff and the message, blocked file names (`.env*`, keys, DB files), and `scripts/check-db-secrets.py` on every staged blob (raw credential patterns from `scripts/secret-patterns.txt`, SQLite magic, archives and unknown binaries unless content-pinned in `scripts/binary-allowlist.txt`).
2. **Pre-push** (`scripts/pre-push-hook.sh`, installed by `scripts/install-hooks.sh`): `scripts/secret-guard.sh push` scans every pushed sha (stash, odd refs, merges), messages, author fields, tags and ref names, and refuses skip-ci markers.
3. **`scripts/gate.sh`:** fails when the hooks are not installed; scans `origin/main..HEAD` and every tracked file; runs the hook tests and `scripts/secret-guard-selftest.sh` (every known bypass replayed with fake keys).
4. **CI `secrets.yml`:** full-history gitleaks and the same file, message and ref checks on every push, tag and PR. The required check is `scan (trusted)`: the `pull_request_target` run, which uses `main`'s workflow, scripts and configs, so a branch cannot weaken it.
5. **Claude Code hook** `block-hook-bypass.js` (exact commands, no text matching): skipping git hooks, `--admin`, approving a PR, any `gh api` write, gists, and credentials or unreadable bodies in `gh pr|issue|release` text. It protects no files.
6. **Scanners never trust the scanned branch:** configs come from this checkout (`main` in CI), `gitleaks:allow` comments and attributes are ignored.

Every secret-prevention file (`scripts/secret-guard-files.txt`) is under `.github/CODEOWNERS` (the self-test checks it), so changing one needs the owner's review. **Ruleset (owner setting):** `main` only through a squash-merged PR, no bypass actors, 0 approvals plus code-owner review, required status checks (a check that `[skip ci]` skips stays pending and blocks the merge), stale approvals dismissed on push, no force pushes or deletions.

Never bypass a hook. If a scan fires: stop, remove the value from the commit (and from history if committed), rotate the credential, and never allowlist a real secret in `.gitleaks.toml`, `.gitleaksignore` or `scripts/binary-allowlist.txt` (those are for reviewed false positives only). Fixture DBs must be built without real settings and `VACUUM`ed.

## Pull requests

Open every PR as the agents' GitHub App, so the owner can approve it: `GH_TOKEN=$(agent-token) gh pr create --title "<area>: <what>" --body-file <file>` (`agent-token` is a local helper that mints the App's one-hour token; if it is missing, ask the owner). Agents never approve a PR and use `gh api` read-only. The body follows [`.github/pull_request_template.md`](.github/pull_request_template.md): `## Why`, `## What changed`, an optional `## Notes`, nothing else. Write for a reviewer of a public repo: short, only what matters, no logs (CI is the record), no local paths, addresses or personal details. `scripts/check-pr-body.py` checks it, in the `pr-body` hook before publishing and in CI (`pr.yml`) on every PR.

**Proof.** Every PR shows that the change works as its body says, in its first comment, posted right after the PR is opened: `GH_TOKEN=$(agent-token) gh pr comment <n> --body-file <file> --attach '<image>#<alt text>'`. Green CI alone is not proof.

- **Visible to a user:** a screenshot of the running app for a state, a short GIF for a sequence (it plays in the PR without a click; about 15 s, 1000 px wide, under 10 MB). Phone width and German too, if they are affected. For a bug, before and after.
- **Not visible:** the few lines of real output that show it (a log, a response, a query result, a measurement before and after) and how they were produced. For a fix, the test that failed before and passes now.
- **Docs or comments only:** say so in one line, no proof needed.

Take it from the real app or command on the PR's last commit that changes behaviour, and say what it does not cover. If a later commit changes what it shows, post it again.

**Only what anyone may see.** The repo is public and an upload cannot be taken back. Record a scratch instance with made-up data, never the hosted or dev instance. Look at every picture and every part of a GIF before posting: no household data, names, addresses, local paths, keys or other windows.

## Dependencies and security checks

A known vulnerability fails CI: `govulncheck` (reachable Go code, `backend.yml` job `vuln`), `bun audit` at high or above (`scripts/check-audit.sh`; an advisory that cannot be fixed yet goes in `scripts/audit-ignore.txt` with an expiry date and a reason), and CodeQL reports SSRF/XSS/injection findings on every PR. `security.yml` runs the first two weekly on main and opens an issue. Fix by upgrading. Without a fix: a frontend advisory goes in `scripts/audit-ignore.txt` only; a Go one is handled in code (refuse the input) and gets a note in `docs/factory/known-issues/`.

## Review

[`REVIEW.md`](REVIEW.md) holds the rules every reviewer follows: what counts as Important, what not to report (anything `scripts/gate.sh` enforces), the nit cap, how a finding is written and verified. Review every PR with the `pr-reviewer` agent (`.claude/agents/pr-reviewer.md`: find, then try to refute each candidate); `go-reviewer` and `silent-failure-hunter` are specialists beside it. `/code-review` reads this file but not `REVIEW.md`, so when you run it, read `REVIEW.md` first and apply it. Keep `REVIEW.md` to review behavior; project rules stay here and in the backend and frontend files. When a finding recurs in review, add a rule to `REVIEW.md`; when a check moves into the gate, add it to "Do not report".

## Required Skills

Load these before writing or modifying the relevant code:

- **`golang-patterns`** — Go code
- **`golang-testing`** — Go tests
- Frontend skills: see [`frontend/CLAUDE.md`](frontend/CLAUDE.md)

## Architecture

### Backend — Hexagonal-Lite (`transport → domain ← adapters`)

See [`backend/CLAUDE.md`](backend/CLAUDE.md) for the full directory breakdown, sqlc workflow, dependencies, and SQLite gotchas.

### Frontend — TanStack Router (file-based)

See [`frontend/CLAUDE.md`](frontend/CLAUDE.md) for the full directory breakdown, data layer, design system, and testing rules.

## Mandatory Guidelines

### 1. Think Before Coding

**Don't assume. Don't hide confusion. Surface tradeoffs.**

Before implementing:

- State your assumptions explicitly. If uncertain, ask.
- If multiple interpretations exist, present them - don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.
- If something is unclear, stop. Name what's confusing. Ask.

### 2. Simplicity First

**Minimum code that solves the problem. Nothing speculative.**

- No features beyond what was asked.
- No abstractions for single-use code.
- No "flexibility" or "configurability" that wasn't requested.
- No error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it.

Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical Changes

**Touch only what you must. Clean up only your own mess.**

When editing existing code:

- Don't "improve" adjacent code, comments, or formatting.
- Don't refactor things that aren't broken.
- Match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it - don't delete it.

When your changes create orphans:

- Remove imports/variables/functions that YOUR changes made unused.
- Don't remove pre-existing dead code unless asked.

The test: Every changed line should trace directly to the user's request.

### 4. Goal-Driven Execution

**Define success criteria. Loop until verified.**

Transform tasks into verifiable goals:

- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

For multi-step tasks, state a brief plan:

```
1. [Step] → verify: [check]
2. [Step] → verify: [check]
3. [Step] → verify: [check]
```
