# What "correct" means, and who decides

The checks below decide whether a change is correct. Agents optimise against
them, so they are protected: `test-integrity` and the `pr-reviewer` guard the
tests and specs (they change with features, which agents review), and
`.github/CODEOWNERS` gives the owner the harness itself (local check, CI, hooks, this
page) and what costs money. Human judgement goes into this page and into the
specs, not into each PR.

## Oracles per area

| Area | Oracle (what decides) | How exact |
|---|---|---|
| Plan generation | **Rule:** hard rules H1-H9 and the soft rules (`docs/PLANNING_ASSISTANT_SPEC.md`, `planning.Check` / `Evaluate`). **Examples:** the eval scenarios (`backend/internal/eval/scenarios/*.json`, their `evaluation` expectations). | Hard rules exact (0 violations); kcal and protein within the scenario's bounds |
| Chat assistant | **Rule:** `docs/BEHAVIOUR_SPEC.md`. **Examples:** `backend/internal/spectest` (one test per spec rule), the facts goldens (`agent/testdata/facts_golden.json`). | Tool results and facts exact; wording only through the kitchen-words list |
| Nutrition | **Rule:** the policy in `planning/policy.go` (sources in its comments): day and week bands, the H9 floor on the normal target. | Exact numbers |
| Importer, shopping list, units | **Examples:** the package tests and their fixtures; `units.Display` rounding table. | Exact |
| Migrations | **Rule:** data shape before and after (`migration_000XX_test.go`), the safe table rebuild in `docs/dev/backend/architecture.md`. | Exact |
| UI | **Examples:** Playwright specs (`frontend/e2e`) against the built app; vitest for logic. | The asserted texts and states |
| Real use | **Production signal:** the live signal of the owner's hosted instance (`scripts/live-signal.py`: failures with their rate, the user's reports, data that cannot be right), the dev instance and GitHub issues. | One fingerprint per cause; a hit on a build that contains the fix reopens it |

The household-judge persona (an LLM comparing two weeks) is **advisory**: it
helps choose between prompt versions and never passes or fails a change.

## Spec and code agree

There is no list of tolerated deviations. A PR that changes behaviour on
purpose changes the spec in the same PR. A spec rule the code does not meet
yet is a backlog item: its spec test builds under `spectest && backlog_<rule>`
and names its open issue (`scripts/check-spec-backlog.sh`); CI fails when a
backlog test starts passing or its issue is closed.

## The verifier is protected

- **Weakened tests need a reason.** `go run ./cmd/test-integrity` (`scripts/check.sh` and CI)
  fails on a deleted test, fewer or weaker assertions, an added skip, a wider
  tolerance or a changed golden, unless a commit has
  `Test-change: <TestName or path> — <why the old check was wrong>`. The
  `pr-reviewer` judges every such reason.
- **New tests are welcome.** Adding tests and scenarios needs no reason.
- **Whoever optimises the product never edits the checks** to pass
  (REVIEW.md, evaluator integrity).

## A bug is closed when a test proves the fix

On a `fix/*` branch, `go run ./cmd/test-integrity -fails-before` (`scripts/check.sh` and CI)
runs the new or edited Go tests on the merge-base: at least one must fail
there (a test failure, not a build failure) and all must pass on HEAD. A bug
no test can reproduce needs `Regression-test: none — <why>`. The issue closes
when that PR merges.

The live signal does not close bugs; it reopens them. Reading it is GET only,
its output (the household's data) stays out of the repo, issues and PRs, and
agents never write to the hosted instance.

## Who approves what

- **The owner:** infrastructure (CI, release, local check, hooks, review rules, this
  page) and anything that costs money (AI cost and caps, provider adapters,
  paid eval and canary runs). `.github/CODEOWNERS` lists the paths.
- **AI agents:** features and fixes, reviewed by the `pr-reviewer` agent, merged
  on green CI.

## Non-goals

`PRODUCT.md` (out of scope), `docs/ARCHITECTURE.md` (Non-Goals), the specs'
out-of-scope sections; no auth, HTTPS or multi-tenancy (single-user, LAN-only).
