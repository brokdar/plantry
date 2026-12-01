# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

# Plantry

Self-hosted weekly meal planner. Single Go binary embeds React SPA, serves from one SQLite file. Must cross-compile to ARM (no CGO); the release image is `linux/amd64`, `linux/arm64` and `linux/arm/v7`. `plantry backup -out <file>` is the supported backup (see `README.md`).

- **Backend detail:** see [`backend/CLAUDE.md`](backend/CLAUDE.md)
- **Deployment context:** single-user, LAN-only — no auth required or expected.
- **Correctness and who approves:** [`docs/factory/CORRECTNESS.md`](docs/factory/CORRECTNESS.md) (oracles per area; weakened tests need a `Test-change:` trailer; a `fix/*` branch proves its fix; the owner approves only the `.github/CODEOWNERS` paths).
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

Both run the cheap checks first (`go vet`, `golangci-lint`, the `GOARCH=arm64` and `GOARCH=arm GOARM=7` cross builds with `CGO_ENABLED=0`, `check-sqlc-usage.sh`, `go tool deadcode -test ./...` (nothing outside `sqlcgen/`), `scripts/check-test-patterns.sh`, the timeout and budget checks, frontend lint/typecheck/knip), so a slip fails in seconds. **T1** then runs `go test ./...` without race and with the test cache on (only changed packages run), the unit tests of changed frontend files (`vitest related`) and only the named e2e specs. **T2** runs, in parallel: `go test ./...` then `go test -race -short` (the SQLite engine is not race-instrumented), vitest + build, and the full e2e suite; then checks the time budgets. Every step prints its time; logs go to a fresh `/tmp/plantry-gate-<lane>-*` directory; one T2 runs at a time on the machine (`flock`); content that passed a mode (tracked and untracked files, specs, skips) exits at once, and every run, cached or not, lands in `~/.local/share/plantry-dev/gate-times.csv` (`python3 -I scripts/gate-stats.py` reports runs, failures, flakes and repeats per PR; set `GATE_CALLER=implementer|orchestrator|fixer`). Skip parts with `GATE_SKIP_BACKEND=1`, `GATE_SKIP_FRONTEND=1`, `GATE_SKIP_E2E=1`. `E2E_LANE` (1-9) gives each worktree its own ports and DBs so several can run e2e at once (see `frontend/playwright.config.ts`); never use lane 0 (port 8080/5173) from a worktree. Prefix every e2e run with it: `E2E_LANE=N bun run e2e -- <specs>`.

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

**Run each check once.** The implementer runs T0 and T1; CI runs T2. The orchestrator, reviewers and fixers never re-run a test the implementer or CI already ran on the same content: `scripts/gate.sh --fast` on content that passed exits at once, and CI's result is `gh pr checks <n>`. A fixer runs only the tests of what it changed. Iteration speed is measured: `scripts/gate-stats.py` (goals: no local T2, no repeats, falling failed runs and minutes per PR).

**Slow tests and timeouts.** When a test or CI step is slow or times out, never raise the timeout or a budget first: profile (`go test -run X -cpuprofile cpu.out ./pkg`, `go tool pprof -top`, or the per-test times in the gate log), find the cause, fix it. Timeouts are tripwires for hangs and are frozen in `test-budget.json`; a change needs `reasons["timeouts:<file>"]`.

**Time budgets (`test-budget.json`, `scripts/test-budget.py`).** Tests may get slower only in proportion to the tests added: per Go package (CPU seconds of its test binary, no race), the race tier, vitest and e2e, `allowed = budget x (1 + tolerance) + new tests x budget / tests`. Anything over fails T2 and CI. Past it only with a higher budget in the same PR and a reason under `reasons` saying why it costs this much and why it cannot be faster (CI checks the reason against `origin/main`, and the PR's Notes name it). A leaf test over `single_test_max_s` fails unless it calls `testhelper.Slow(t, reason)` (skipped under `-short`, so the race tier leaves it out; the no-race pass runs it) and is listed under `slow_tests`. `--write` lowers beaten budgets (the ratchet) and never raises one; run it when a PR makes tests faster. CI (GitHub's 4-vCPU runner) is the reference machine: a test that is fast on 28 local cores can be 10x slower there, so budgets count CPU, not wall. The gate runs each test binary with `GOMAXPROCS=4` (CI's size; fewer idle scheduler threads to spin) and probes the machine speed during the run (`scripts/cpu-exec.py` with `CALIB_BIN`: a 0.5 CPU-s probe every 8 s from the 4th second, the best counts; a binary that ends sooner is probed once afterwards if it used over 1 CPU-s), so a package's CPU is scaled by the speed under the load it ran in, not the quieter one at the end of the gate. Binaries that use 1 CPU-s or less get no calibration (they use the end-of-run speed). The single-test check divides each leaf's elapsed time by that package's measured slowdown (never below 1), so a loaded machine does not fail a CPU-bound test but a test that waits (channel, I/O) still counts in full; with no calibration (CI) it is the raw wall time against 30 s.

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

**Threat model.** (1) Every *accidental* route is closed completely: a careless human or agent following normal git and gh workflows (a key in a file, a commit message, a tag message, a PR body; a stash, a tag or `refs/custom/x` pushed; a forgotten `--no-verify`). (2) *Deliberate local evasion* is hardened where practical, and the residual risk is stated: a determined local actor (a script file that runs the commands, a command built from pieces, another git binary) can always get past a local hook. (3) **GitHub push protection** (server side, on for this repo) is the layer no local actor can switch off. CI runs after the push, so it is a *detective* layer and cannot keep a secret out; until the ruleset below is on, that is all it is.

Layers, so one bypass is not enough. **Preventive** (before anything leaves the machine): 1, 2, 5, 6 and GitHub push protection. **Detective:** 3, 4.

1. **prek pre-commit and commit-msg:** `gitleaks` over the staged diff (pinned in `mise.toml` and by SHA-256 of the binary in `scripts/gitleaks-binary.sha256`, never by `version` output; `.gitleaks.toml` is the vendored default rules with the global path allowlist removed, plus ours), blocked file names (case-insensitive: `.env*` except `*.example`, `secret.key`, `*.pem`, `*.key`, ssh keys, `.claude/settings.local.json`, DB names incl. `.db3`/`-wal`/`-shm`), and `scripts/check-db-secrets.py` on every staged blob: the raw credential patterns (`scripts/secret-patterns.txt`, shared with `TestFixtureDBsCarryNoCredentials`) over text and binary alike, whatever `.gitattributes` says; SQLite magic on any name; archives and unknown binaries rejected unless the blob's SHA-256 is listed with a reason in `scripts/binary-allowlist.txt` (content-pinned, never a path). The commit message gets the same patterns.
2. **pre-push** is `.git/hooks/pre-push` = `scripts/pre-push-hook.sh`, not a prek hook: prek does not forward git's stdin, so only a thin wrapper learns which refs and shas are pushed. It runs `scripts/secret-guard.sh push`, which scans the new commits of **every pushed sha** (stash, dangling sha, `refs/custom/*`; merges included, `gitleaks -m --text`) minus what `git ls-remote <remote>` lists (never local `refs/remotes/*`, which can be forged), the commit messages and author/committer fields, annotated tag messages and ref names, refuses tags or refs that point at a blob or tree, refuses skip-ci markers, then chains prek's other pre-push hooks. Install: `scripts/install-hooks.sh` (it runs `prek install` for pre-commit and commit-msg and writes the wrapper); a plain `prek install` replaces the wrapper and `scripts/gate.sh` fails until you rerun the script.
3. **`scripts/gate.sh`:** fails when the hooks are not installed (the wrapper must equal `scripts/pre-push-hook.sh`), scans `origin/main..HEAD` and every tracked file, runs the hook tests and `scripts/secret-guard-selftest.sh`, which replays every known bypass in a throwaway repo with fake keys and asserts the specific reason each is refused.
4. **CI `secrets.yml`:** full-history gitleaks (pinned, SHA-256 checked) plus the file, message and ref-name checks and the same self-tests, on every PR (`pull_request_target`, so the workflow and all scripts and configs come from `main`, never from the branch under test), push and tag. Findings fail every run (no advisory mode, also in the bootstrap run of the PR that introduces the workflow, which scans with its own scripts because `main` has none yet). A PR that changes a guard file (`scripts/secret-guard-files.txt`) fails unless the owner puts the label `secret-guard-change` on it. GitHub skips workflows when the head commit message contains `[skip ci]` (and similar markers); that cannot be switched off, so the ruleset below, which makes a skipped required check block the merge, is what closes it.
5. **Claude Code hook** `block-hook-bypass.js` (threat model in its header): a shell tokenizer that blocks `--no-verify` (and abbreviations) / `-n`, `SKIP=`, `PREK_*`, `GIT_*` (identity/editor variables excepted) and `PATH`/`PYTHON*`/`BASH_ENV` next to git, prek or a guard script, `git -c`, `core.hooksPath`, `core.attributesFile`, git aliases that carry `--no-verify` or `hooksPath` (and using one), writes to `.git/config`, `~/.gitconfig` and `.git/info/attributes`, `git update-ref` / `git fetch` into `refs/remotes`, `python -c` / `node -e` / heredoc code that mentions `--no-verify`, `.git/hooks`, `hooksPath` or a guard file, touching `.git/hooks` from any cwd, `git add -f`, Bash writes to the guard files (Edit/Write are fine), also inside `bash -c`, `eval`, heredocs and `$(...)`. For gh: `--admin`, the `secret-guard-change` label, `gh label`, `gh workflow disable`, `gh api` writes to labels, rulesets, branches, protection, actions, workflows. Its publish-time scan runs the raw credential patterns over the title, body and body-file text of `gh pr|issue create|edit|comment`, `gh pr review`, `gh release create|edit`, `gh gist create|edit` (file contents) and `gh api` with `-f/-F/--field/--raw-field/--input` on `comments`, `reviews`, `issues`, `pulls`, `releases`, `gists` or `graphql` paths (field values, `@file` and `--input` contents), reads `$(cat file)` and `` `cat file` `` bodies when the file is a literal path, and blocks on a hit. A gh publish command whose text is a command substitution it cannot resolve is blocked (use `--body-file`). Still unscanned (residual risk, server-side push protection and CI are the backstop): text sent by a script file or an interpreter, other `gh api` routes and non-gh clients (`curl`), variables (`$BODY`) and substitutions other than `cat <literal file>` outside the gh publish commands above, and files created by an earlier command in the same line.
6. **gitleaks and the raw patterns** never trust the scanned repo: `.gitleaks.toml`, `.gitleaksignore` and the pattern lists come from this checkout (`origin/main` in CI), `gitleaks:allow` comments are ignored, and attributes cannot hide content (`GIT_ATTR_SOURCE` is the empty tree, `git log --text`, system and global attributes files off, a non-empty `.git/info/attributes` is refused).

**Owner setting (not done by agents), the ruleset to enable after this merges:** Settings > Rules > Rulesets > New branch ruleset, target `main`, enforcement Active, **no bypass actors**; enable "Require a pull request before merging", "Require status checks to pass" with the check `scan` (the job of `secrets.yml`), "Block force pushes" and "Restrict deletions". A required check that `[skip ci]` skips stays pending and blocks the merge. Until then CI is detective only, `gh pr merge --admin` works, and the `secret-guard-change` label is only as trustworthy as the account that can apply it.

Never bypass a hook. If a scan fires: stop, remove the value from the commit (and from history if committed), rotate the credential, and never allowlist a real secret in `.gitleaks.toml`, `.gitleaksignore` or `scripts/binary-allowlist.txt` (those are for reviewed false positives only). Fixture DBs must be built without real settings and `VACUUM`ed.

## Pull requests

Open every PR as the agents' GitHub App, so the owner can approve it: `GH_TOKEN=$(agent-token) gh pr create --title "<area>: <what>" --body-file <file>`. The body follows [`.github/pull_request_template.md`](.github/pull_request_template.md): `## Why`, `## What changed`, an optional `## Notes`, nothing else. Write for a reviewer of a public repo: short, only what matters, no logs (CI is the record), no local paths, addresses or personal details. `scripts/check-pr-body.py` checks it, in the `pr-body` hook before publishing and in CI (`pr.yml`) on every PR.

## Dependencies and security checks

A known vulnerability fails CI: `govulncheck` (reachable Go code, `backend.yml` job `vuln`), `bun audit` at high or above (`scripts/check-audit.sh`; an advisory that cannot be fixed yet goes in `scripts/audit-ignore.txt` with an expiry date and a reason), and CodeQL reports SSRF/XSS/injection findings on every PR. `security.yml` runs the first two weekly on main and opens an issue. Fix by upgrading; an advisory without a fix is handled in code (refuse the input) and gets a note in `docs/factory/known-issues/`.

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
