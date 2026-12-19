# Plantry

Self-hosted weekly meal planner: one Go binary with an embedded React SPA and one SQLite file. Single user, LAN only, no auth by design. Must cross-compile without CGO (amd64, arm64, arm/v7). The repo is public.

Read the file for the area you change: [`backend/CLAUDE.md`](backend/CLAUDE.md), [`frontend/CLAUDE.md`](frontend/CLAUDE.md). What counts as correct: [`docs/factory/CORRECTNESS.md`](docs/factory/CORRECTNESS.md). Before a fix, search [`docs/factory/known-issues/`](docs/factory/known-issues/).

## How work flows

1. **Scope is frozen at the start.** Ideas and findings that are not bugs of this change become a follow-up PR.
2. **One slice = one fresh agent = one PR based on `main`**, about 45 minutes or less. Never base a PR on another PR: CI does not run there. Risky backend work and migrations merge first, the UI after them.
3. **A PR means done and verified.** No drafts, no PR or push to find out whether tests pass. Before it opens, in this order: the result matches the request, checked by using it in the running app; the review is done and its findings are fixed; `scripts/check.sh --full` passes on the final commit; the proof is recorded.
4. **CI confirms, it does not search.** The orchestrator watches it. A red PR is an escape: stop other work, read every failure, reproduce and fix them all locally, run `--full`, push once. Red a second time: stop and find out why the local check missed it before pushing again.
5. Two writers at once only on separate files, each in its own worktree and `E2E_LANE`, with the API types merged first.
6. **One review round on the finished branch, before the PR** (`pr-reviewer`, rules in `REVIEW.md`; over about 1,500 changed lines two or three in parallel by area). Then check only the fix diff. Merge when `CI` is green.
7. Remove the worktree, branch and scratch data when the PR merges.

## Checks

| When | Command |
|---|---|
| While editing | `go test ./<pkg> -run <Test>`, `bunx vitest related --run <files>`, `E2E_LANE=N bun run e2e -- <spec>` |
| After a batch of edits | `scripts/check.sh [specs you touched]` (only what changed) |
| Once, before the PR | `scripts/check.sh --full` (everything, about 2 min) |
| On the PR | CI repeats it on a clean machine; green CI is required to merge |

- Nobody repeats a check that passed on the same content. Whole suites run only through `--full` and in CI, never by hand.
- Use lanes 1-9 in a worktree; lane 0 (ports 8080/5173) is the dev instance.
- **Flaky test** (failed, then passed): on a PR it is a warning, on `main` it makes the run red and opens an issue. While an issue "Main is red" or "Flaky tests" is open, no new feature starts. Fix the root cause in a `fix/*` branch; never add a retry, skip, sleep or longer timeout. Past flakes were often real Undo bugs.
- **Slow test or timeout:** profile and fix the cause first. How to write fast tests: [`docs/dev/testing.md`](docs/dev/testing.md).
- A weakened test needs a `Test-change:` trailer. A `fix/*` branch needs a test that fails without the fix.

## Pull requests

- Open as the agents' App: `GH_TOKEN=$(agent-token) gh pr create --title "<area>: <what>" --body-file <file>`. Write the body file in an earlier command. Sections `## Why`, `## What changed`, optional `## Notes`; check it with `python3 -I scripts/check-pr-body.py < <file>` before publishing.
- **Proof** is recorded before the PR and posted as its first comment: screenshots or GIFs of every visible change (phone and German if affected), otherwise the few lines of real output that show it. Attach with `gh pr comment <n> --body-file <file> --attach '<image>#<alt text>'`; a GIF is about 15 s, 1000 px wide, under 10 MB. If a later fix changes what it shows, retake that part.
- Public content only: a scratch instance with made-up data, never the hosted or dev instance. Look at every image first.
- The owner approves only `.github/CODEOWNERS` paths. Agents never approve, never use `--admin`, and use `gh api` read-only.

## Never

- **Secrets:** no key, token, `.env`, `secret.key` or database with credentials in any commit, ref, message, PR or issue. Never bypass a hook. If a scan fires: stop, remove the value, rotate it. Layers and known vulnerabilities: [`docs/dev/secrets.md`](docs/dev/secrets.md).
- **The owner's data:** the hosted instance is GET only (`python3 -I scripts/live-signal.py pull` says what is new there; its output stays private; `set <fingerprint> fixed --commit <sha>` when a fix merges). Never reset an instance whose address the owner has.
- **The main checkout:** never switch its branch; it holds the owner's uncommitted work.
- **Plans and reports** never go into the repo.

## How to write code

Smallest change that solves the task, in the style of the code around it. No speculative options or abstractions, no unrelated cleanup; remove what your change made unused. Say so when a simpler way exists or the request is unclear.

## Keeping this lean

A new rule, hook, script or CI step needs a loss that really happened, and removes something of at least the same size. This file stays under 80 lines, `backend/CLAUDE.md` and `frontend/CLAUDE.md` under 100 each. How a feature works belongs in code or `docs/dev/`, not here.
