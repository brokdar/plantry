#!/usr/bin/env bash
# Merge gate, two tiers (see "Test speed contract" in CLAUDE.md).
#
#   scripts/gate.sh --fast [specs]  T1, per fix batch (~1 min): cheap checks,
#                                   go test without race (cache on), frontend
#                                   lint/typecheck/knip + unit tests of changed
#                                   files, e2e only for the named specs
#   scripts/gate.sh [specs]         T2, once per PR / hand-back (~2.5 min): cheap
#                                   checks, then in parallel: go test (no race,
#                                   then -race -short), vitest + build, e2e
#   GATE_SKIP_BACKEND=1 / GATE_SKIP_FRONTEND=1 / GATE_SKIP_E2E=1 skip a part
#
# T2 runs in CI (the same checks, required before merge). Locally it needs
# GATE_FULL_REASON="<why>" (chasing a flake or a data race, CI down): a local
# T2 next to CI's adds time and no quality.
#
# Cheap checks run first, so a lint or deadcode slip fails in seconds, not
# after the tests. Every step prints its time. Budgets (test-budget.json) are
# checked on the measured CPU and wall time: tests may get slower only in
# proportion to the tests added, or with a written reason. A pass is
# remembered per content (tracked and untracked files, mode, specs, skips): a
# rerun on the same content exits at once. Every run, cached or not, is
# logged to ~/.local/share/plantry-dev/gate-times.csv (scripts/gate-stats.py
# reads it: runs, failures, flakes and repeats per PR).
#
# Set E2E_LANE (1-9) when several worktrees run e2e at once (see
# frontend/playwright.config.ts). Logs land in a fresh directory per run.
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
MODE=full
if [ "${1:-}" = "--fast" ]; then MODE=fast; shift; fi
SPECS=("$@")
LOG="$(mktemp -d "/tmp/plantry-gate-${E2E_LANE:-0}-XXXX")"
export GOWORK=off
# -trimpath: cache entries are keyed on content, not the worktree directory, so
# all worktrees share one Go build cache instead of each adding its own.
export GOFLAGS="${GOFLAGS:+$GOFLAGS }-trimpath"
RACE_FLAGS=(-race -short -gcflags=modernc.org/sqlite/...=-race=false)
CPU_EXEC="$ROOT/scripts/cpu-exec.py"
CALIB_BIN="$LOG/calibrate" # built by tests_backend, read by cpu-exec.py
export CALIB_BIN
BUDGET="$ROOT/scripts/test-budget.py"

if [ "$MODE" = full ] && [ -z "${GATE_FULL_REASON:-}" ]; then
  echo "T2 runs in CI (required before merge); locally run: scripts/gate.sh --fast [specs you touched]." >&2
  echo "A local T2 needs GATE_FULL_REASON=\"<why>\" (chasing a flake or data race, CI down)." >&2
  exit 2
fi

"$ROOT/scripts/disk-guard.sh" || exit 1

SKIPS="${GATE_SKIP_BACKEND:+b}${GATE_SKIP_FRONTEND:+f}${GATE_SKIP_E2E:+e}"
CSV="$HOME/.local/share/plantry-dev/gate-times.csv"
mkdir -p "$(dirname "$CSV")"
# log SECONDS STATUS CACHED: one CSV row per run (scripts/gate-stats.py).
log_run() {
  printf '%s,%s,%s,%s,%s,%s,%s,%s\n' "$(date -Is)" "$MODE" "$(git -C "$ROOT" rev-parse --short HEAD)" \
    "$1" "$2" "${KEY:0:12}" "$3" "${SKIPS:--}" >>"$CSV"
}

# Pass cache, keyed on content: HEAD's tree, the uncommitted diff and every
# untracked, non-ignored file (Go compiles an untracked .go file, so it must
# count), plus mode, specs and skips, the branch (fix/* runs fails-before),
# the merge-base (test-integrity and the secret scan read base..HEAD) and the
# messages of base..HEAD (their trailers decide test-integrity and
# fails-before, so a trailer fix is new content, not a flake). A rerun on the
# same content is free.
PASS_DIR="${XDG_CACHE_HOME:-$HOME/.cache}/plantry-gate"
mkdir -p "$PASS_DIR"
content_key() {
  {
    git -C "$ROOT" rev-parse 'HEAD^{tree}'
    git -C "$ROOT" diff HEAD --binary
    (cd "$ROOT" && git ls-files -o --exclude-standard -z | xargs -0 -r sha256sum)
    printf '%s|%s|%s|%s|%s' "$MODE" "${SPECS[*]:-}" "$SKIPS" "$(git -C "$ROOT" branch --show-current)" \
      "$(git -C "$ROOT" merge-base origin/main HEAD 2>/dev/null)"
    git -C "$ROOT" log --format=%B origin/main..HEAD 2>/dev/null
  } | sha256sum | cut -c1-40
}
KEY="$(content_key)"
if [ -f "$PASS_DIR/$KEY" ]; then
  echo "already green: this content passed the $MODE gate ($(cat "$PASS_DIR/$KEY")); nothing to rerun"
  log_run 0 0 1
  exit 0
fi

# One T2 gate at a time on the machine: parallel race runs fight for cores.
if [ "$MODE" = full ]; then
  exec 9>/tmp/plantry-gate.lock
  flock -n 9 || { echo "another full gate is running; waiting for it"; flock 9; }
fi

# calib prints this machine's speed (a fixed CPU workload): the budgets are
# scaled by it, measured right after the tests, under the same load.
calib() { (cd "$ROOT" && go run scripts/calibrate.go); }

step() { # step NAME CMD... : run, time, log
  local name=$1 s=$SECONDS; shift
  if "$@" >>"$LOG/$name.log" 2>&1; then
    echo "PASS $name ($((SECONDS - s))s)"
  else
    echo "FAIL $name ($((SECONDS - s))s, log: $LOG/$name.log)"
    echo "$name" >>"$LOG/failed-steps"
    return 1
  fi
}

# --- cheap checks (seconds) -------------------------------------------------
checks_backend() {
  cd "$ROOT/backend" &&
    step vet go vet ./... &&
    step golangci-lint golangci-lint run --allow-serial-runners &&
    step build-arm64 env GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null ./cmd/plantry &&
    step build-armv7 env GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o /dev/null ./cmd/plantry &&
    step sqlc-usage bash scripts/check-sqlc-usage.sh &&
    step deadcode deadcode &&
    step test-patterns bash "$ROOT/scripts/check-test-patterns.sh" &&
    step spec-backlog bash "$ROOT/scripts/check-spec-backlog.sh" &&
    step test-integrity go run ./cmd/test-integrity &&
    fails_before &&
    step budget-unit python3 -I -m unittest discover -s "$ROOT/scripts" -p "test_*.py"
}
# A fix branch proves its fix: a new or edited test fails on the merge-base
# and passes on HEAD (the closure rule in docs/factory/CORRECTNESS.md).
fails_before() {
  case "$(git -C "$ROOT" branch --show-current)" in
    fix/*) step fails-before go run ./cmd/test-integrity -fails-before ;;
    *) return 0 ;;
  esac
}
deadcode() {
  local out
  out="$(go tool deadcode -test ./... | grep -v '/sqlcgen/' || true)"
  if [ -n "$out" ]; then echo "$out"; return 1; fi
}
checks_frontend() {
  cd "$ROOT/frontend" && bun install --frozen-lockfile >/dev/null &&
    step lint bun run lint &&
    step typecheck bun run typecheck &&
    step knip bun run knip &&
    step legacy bun run check:legacy
}

# Secret prevention (see "Secrets" in CLAUDE.md): prek hooks installed, gitleaks
# (merges included) and the file/binary/DB checks over the commits this branch
# adds, the whole history with this branch's scanner config (as CI scans it:
# a config change must not turn an old commit into a finding), every tracked file, the bypass-hook tests, and the self-test that
# replays every known bypass in a throwaway repo.
checks_secrets() {
  cd "$ROOT" &&
    step secret-hooks bash scripts/secret-guard.sh hooks &&
    step secret-scan bash scripts/secret-guard.sh range origin/main HEAD &&
    step secret-history bash scripts/secret-guard.sh ci &&
    step secret-dbs python3 -I scripts/check-db-secrets.py --tracked &&
    step secret-hook-tests node --test .claude/hooks/block-hook-bypass.test.js &&
    step hygiene-hook-tests node --test .claude/hooks/test-hygiene.test.js &&
    step pr-body-hook-tests node --test .claude/hooks/pr-body.test.js &&
    step secret-selftest bash scripts/secret-guard-selftest.sh
}

# --- tests ------------------------------------------------------------------
tests_backend() {
  cd "$ROOT/backend" || return 1
  local cpu="$LOG/go-cpu.jsonl" rcpu="$LOG/go-race-cpu.jsonl"
  if [ "$MODE" = fast ]; then
    # Cache on: only packages whose code or dependencies changed run.
    step go-test go test -p 4 ./...
    return
  fi
  (cd "$ROOT" && go build -o "$CALIB_BIN" scripts/calibrate.go) || rm -f "$CALIB_BIN"
  # The step logs are the -json streams the budget check reads.
  step go-test env GO_TEST_CPU_LOG="$cpu" go test -p 4 -count=1 -json -exec "$CPU_EXEC" ./... || {
    grep -E '"Action":"fail"' "$LOG/go-test.log" | grep -oE '"Package":"[^"]+","Test":"[^"]+"' | sort -u | head -20
    return 1
  }
  step go-race env GO_TEST_CPU_LOG="$rcpu" go test -p 8 -count=1 -timeout 5m -json -exec "$CPU_EXEC" "${RACE_FLAGS[@]}" ./... || {
    grep -E '"Action":"fail"|WARNING: DATA RACE' "$LOG/go-race.log" | grep -oE '"Package":"[^"]+","Test":"[^"]+"|DATA RACE' | sort -u | head -20
    return 1
  }
  TEST_BUDGET_CALIB="$(calib)" && export TEST_BUDGET_CALIB &&
    step go-budget python3 "$BUDGET" go "$LOG/go-test.log" "$cpu" &&
    step race-budget python3 "$BUDGET" race "$LOG/go-race.log" "$rcpu"
}
tests_frontend() {
  cd "$ROOT/frontend" || return 1
  if [ "$MODE" = fast ]; then
    local changed
    changed="$(git -C "$ROOT" diff --name-only HEAD -- frontend/src; git -C "$ROOT" diff --name-only origin/main...HEAD -- frontend/src)"
    changed="$(printf '%s\n' "$changed" | sort -u | sed 's#^frontend/##' | grep -E '\.(ts|tsx)$' || true)"
    if [ -z "$changed" ]; then echo "SKIP vitest (no frontend source changed)"; return 0; fi
    # shellcheck disable=SC2086
    step vitest bunx vitest related --run $changed
    return
  fi
  step vitest bunx vitest run --maxWorkers=8 --reporter=default --reporter=json --outputFile.json="$LOG/vitest.json" &&
    { TEST_BUDGET_CALIB="$(calib)" && export TEST_BUDGET_CALIB; } &&
    step vitest-budget python3 "$BUDGET" vitest "$LOG/vitest.json" &&
    step build bun run build
}
tests_e2e() {
  if [ "$MODE" = fast ] && [ ${#SPECS[@]} -eq 0 ]; then
    echo "SKIP e2e (fast gate: name the specs you touched)"
    return 0
  fi
  cd "$ROOT/frontend" || return 1
  if [ ${#SPECS[@]} -gt 0 ]; then
    step e2e bun run e2e -- "${SPECS[@]}"
    return
  fi
  step e2e env PLAYWRIGHT_JSON_OUTPUT_NAME="$LOG/e2e.json" bun run e2e -- --reporter=list,json &&
    { TEST_BUDGET_CALIB="$(calib)" && export TEST_BUDGET_CALIB; } &&
    step e2e-budget python3 "$BUDGET" e2e "$LOG/e2e.json"
}

timeouts() { step timeouts python3 "$BUDGET" timeouts && step budget-diff python3 "$BUDGET" diff; }

run_parts() { # run the given functions in parallel, fail if any fails
  local pids=() names=() status=0 i
  for f in "$@"; do "$f" & pids+=($!); names+=("$f"); done
  for i in "${!pids[@]}"; do wait "${pids[$i]}" || status=1; done
  return $status
}

start=$SECONDS
echo "gate $MODE, logs in $LOG"
status=0
parts=()
[ -z "${GATE_SKIP_BACKEND:-}" ] && parts+=(checks_backend)
[ -z "${GATE_SKIP_FRONTEND:-}" ] && parts+=(checks_frontend)
parts+=(timeouts checks_secrets)
run_parts "${parts[@]}" || status=1

# Backend tests, frontend tests and e2e in parallel: 126 s together against
# 180 s one after the other (measured on the 28-core dev box).
if [ $status -eq 0 ]; then
  parts=()
  [ -z "${GATE_SKIP_BACKEND:-}" ] && parts+=(tests_backend)
  [ -z "${GATE_SKIP_FRONTEND:-}" ] && parts+=(tests_frontend)
  [ -z "${GATE_SKIP_E2E:-}" ] && parts+=(tests_e2e)
  [ ${#parts[@]} -gt 0 ] && { run_parts "${parts[@]}" || status=1; }
fi

# Flaky tests are caught, never re-run to green (CLAUDE.md "Flaky tests"): a
# failure is remembered for its content, and when the same content later
# passes, the earlier failure was a flake. The gate then fails and names it;
# only a change of content (the root-cause fix) passes again. Results count
# only for content that did not change while the gate ran.
FAIL_DIR="$PASS_DIR/failed"
mkdir -p "$FAIL_DIR"
logged=$status
if [ "$(content_key)" = "$KEY" ]; then
  if [ $status -ne 0 ]; then
    { date -Is; cat "$LOG/failed-steps" 2>/dev/null; } >>"$FAIL_DIR/$KEY"
  elif [ -f "$FAIL_DIR/$KEY" ]; then
    echo "FLAKY: this exact content failed before and passes now. Failed earlier:" >&2
    grep -v '^[0-9]\{4\}-' "$FAIL_DIR/$KEY" | sort -u | sed 's/^/  - /' >&2
    echo "Fix the root cause now, in a fix/ branch: never re-run, retry, skip or raise a timeout, and never defer it." >&2
    echo "Reproduce with go test -run <Test> -count=50 or bun run e2e -- <spec> --repeat-each=30 (CLAUDE.md \"Flaky tests\")." >&2
    status=1
    logged=3
  else
    date -Is >"$PASS_DIR/$KEY"
  fi
fi
verdict=PASS
[ $status -ne 0 ] && verdict=FAIL
[ "$logged" = 3 ] && verdict="FAIL (flaky)"
echo "--- gate $MODE: $verdict in $((SECONDS - start))s"
grep -hE '^(--- FAIL|FAIL\s|panic:)|BUDGET FAIL|[0-9]+ (passed|failed|flaky)|^\s*(Test Files|Tests)\s' "$LOG"/*.log 2>/dev/null | tail -30
log_run "$((SECONDS - start))" "$logged" 0
exit $status
