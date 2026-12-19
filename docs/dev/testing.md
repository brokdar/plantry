# Testing: fast tests, flaky tests, disk limits

The commands and when to run them are in the root [`CLAUDE.md`](../../CLAUDE.md), "Checks". `scripts/check.sh` prints one line per step and, on a failure, its first errors and the log path (`/tmp/plantry-check-<lane>-*`). Only one check runs at a time on the machine, the next one waits. `--full` runs the race tests only when the branch touches concurrency, and the fails-before proof only on a `fix/*` branch; CI uses the same rule for its race job (`scripts/ci-changes.sh`) and runs every job on `main`.

`E2E_LANE` (1-9) gives each worktree its own ports and databases, so several can run e2e (see `frontend/playwright.config.ts`).

## Flaky tests

A flaky test failed and passed on the same content: `check.sh --full` names it, a PR run shows a warning, a run on `main` fails and `health.yml` opens an issue. Its weekly hunt runs every Go test and every spec 3 times.

- Reproduce by repetition: `go test ./<pkg> -run <Test> -count=50`, `E2E_LANE=N bun run e2e -- <spec> --repeat-each=30`.
- Find the root cause, then prove the fix with the same repetition. When no deterministic test can reproduce it, the commit carries `Regression-test: none — flaky: <test>, <N> runs pass`.
- Never re-run until it is green, add or raise a retry, skip, sleep or raise a timeout.
- A recurring cause gets a note in [`docs/factory/known-issues/`](../factory/known-issues/).

## Fast tests

There are no time budgets. Job timeouts are tripwires for hangs: when a test or a job gets slow, profile it first (`go test -run X -cpuprofile cpu.out ./pkg`, `go tool pprof -top`) and fix the cause. CI's runner has 4 vCPUs, so a test that is fast on a large machine can be much slower there.

A test that is slow by nature calls `testhelper.Slow(t, reason)`: it is skipped under `-short`, so the race run leaves it out and the normal run covers it.

Each of these patterns once cost minutes per run:

- A fixture rebuilt in every test or subtest: build it once per process and copy the database (`testhelper.SnapshotDB` / `NewTestDBFrom`; the agent week fixture does).
- An own SQLite DSN in a test: use `testhelper.NewTestDB`, `DSN` or `DSNWith` (fsync off; planning went from 50 s to 8 s).
- A scenario sweep in a unit test, or one run serially: run it once, in parallel (`eval.Config.Parallel`), and give a golden test the fewest scenarios that cover its format.
- A full re-evaluation with options inside a candidate loop: candidate checks use `evaluateWith(..., noOptions)`; a per-call reload of the plan state (the `Builder` memo covers it) or of the same SQL (the statement cache covers it).
- `time.Sleep` to wait for a clock: set the stored time instead.
- A serial Playwright project at the end of the run: give the specs their own server and data (global-settings has its own) instead of serializing them.
- Polling a background job in a loop: the background task notifies when it ends.
- `go test -count=1`: it switches off the test cache, which is what runs only the affected packages. Use it only to chase a flake.

## Disk limits

`scripts/disk-guard.sh` runs first in the check: it fails when `/` or `/mnt/c` (the WSL vhdx) has under 30 GB free (`DISK_MIN_FREE_GB`), runs `go clean -cache` when the Go cache passes 20 GB (`GOCACHE_MAX_GB`), and fails when `~/.local/share/plantry-dev` plus the Go cache pass 60 GB (`DEV_DATA_MAX_GB`).

The check builds with `-trimpath`, so worktrees share cache entries. One worktree per live task, removed (`git worktree remove`, `git worktree prune`) when its PR merges.

Paid-run data in `~/.local/share/plantry-dev/loop` can be packed for archiving with `python3 -I m3/dbpack.py pack <series>`; `run.py` rescore and replay read packed series directly through temporary copies and never unpack or re-pack them, and replay output stays raw (about 0.7 GB per dev replay), so delete or pack replay series you no longer need. `go clean -cache` is safe anytime.
