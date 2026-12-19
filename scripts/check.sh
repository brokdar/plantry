#!/usr/bin/env bash
# While building:    scripts/check.sh [e2e specs]   only what changed
# Before a PR, once: scripts/check.sh --full        everything, on a clean commit
# A PR is opened only after --full passed. CI then confirms it on a clean machine.
#   CHECK_BASE=origin/main scripts/check.sh   widen the range to the whole branch
#   E2E_LANE=N                                ports and DBs of this worktree (1-9)
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.quotepath GIT_CONFIG_VALUE_0=off # plain file names
export GOWORK=off GOFLAGS="${GOFLAGS:+$GOFLAGS }-trimpath" # one Go cache for all worktrees
FULL=; [ "${1:-}" = --full ] && { FULL=1; CHECK_BASE=origin/main; shift; }
if [ -n "$FULL" ] && [ -n "$(git status --porcelain)" ]; then echo "check: commit first, --full proves a commit"; exit 1; fi
LOG="$(mktemp -d "/tmp/plantry-check-${E2E_LANE:-0}-XXXX")"
BASE="${CHECK_BASE:-$(git rev-parse --abbrev-ref '@{upstream}' 2>/dev/null || echo origin/main)}"

scripts/disk-guard.sh || exit 1
bash scripts/secret-guard.sh hooks || exit 1
# One check at a time on this machine: parallel load has crashed WSL twice.
exec 9>/tmp/plantry-check.lock
flock -n 9 || { echo "waiting for another check"; flock 9; }

changed="$({ git diff --name-only --diff-filter=d "$BASE"...HEAD; git diff --name-only --diff-filter=d HEAD
  git ls-files -o --exclude-standard; } | grep -v '\.md$' | sort -u)"
mapfile -t ts < <(grep -E '^frontend/.*\.tsx?$' <<<"$changed" | sed 's#^frontend/##')
mapfile -t src < <(printf '%s\n' "${ts[@]:-}" | grep '^src/')
deleted="$(git diff --name-only --diff-filter=D "$BASE" -- backend frontend)"
go_changed() { [ -n "$FULL" ] || grep -q '^backend/' <<<"$changed"$'\n'"$deleted"; }
fe_changed() { [ -n "$FULL" ] || grep -q '^frontend/' <<<"$changed"$'\n'"$deleted"; }

step() { # step NAME DIR CMD...
  local name=$1 dir=$2 s=$SECONDS; shift 2
  if (cd "$dir" && timeout 600 "$@") >"$LOG/$name.log" 2>&1 9>&-; then
    echo "ok   $name $((SECONDS - s))s"; grep -A5 -E '^ +[0-9]+ flaky' "$LOG/$name.log" && touch "$LOG/flaky"; return 0
  fi
  echo "FAIL $name $((SECONDS - s))s  log: $LOG/$name.log"
  grep -v '✓' "$LOG/$name.log" | grep -E -- '--- FAIL|^FAIL|panic:|error|Error|✘|✗|×|BLOCKED|unused' | head -15 | grep . || tail -8 "$LOG/$name.log"
  return 1
}
all() { local p=() r=0 x; for x in "$@"; do "$x" & p+=($!); done; for x in "${p[@]}"; do wait "$x" || r=1; done; return $r; }

s_harness() {
  grep -qE '^(scripts|\.claude|\.github)/|^prek\.toml$' <<<"$changed" || return 0
  step hook-tests . bash -c 'node --test .claude/hooks/*.test.js' &&
    step script-tests . python3 -I -m unittest discover -s scripts -p 'test_*.py'
}
s_go() {
  go_changed || return 0
  step go-lint backend golangci-lint run --allow-serial-runners && step test-integrity backend go run ./cmd/test-integrity || return 1
  [ -n "$FULL" ] || return 0
  step mod-tidy backend go mod tidy -diff && step arm64 backend env GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null ./cmd/plantry &&
    step armv7 backend env GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o /dev/null ./cmd/plantry &&
    step sqlc-drift backend sqlc diff && step sqlc-usage backend bash scripts/check-sqlc-usage.sh && step spec-backlog backend bash ../scripts/check-spec-backlog.sh &&
    step deadcode backend bash -c 'o="$(go tool deadcode -test ./...)" || exit 1; ! grep -v /sqlcgen/ <<<"$o" | grep .' || return 1
  case "$(git branch --show-current)" in fix/*) step fails-before backend go run ./cmd/test-integrity -fails-before ;; esac
}
s_fe() {
  fe_changed || return 0
  [ -d frontend/node_modules ] || step install frontend bun install --frozen-lockfile || return 1
  if [ -n "$FULL" ]; then step prettier frontend bunx prettier --check . && step eslint frontend bun run lint && step legacy frontend bun run check:legacy || return 1; fi
  [ -n "$FULL" ] || [ ${#ts[@]} -eq 0 ] || step eslint frontend bunx eslint --no-warn-ignored "${ts[@]}" || return 1
  step types frontend bunx tsc -b --noEmit && step knip frontend bunx knip
}
t_go() {
  go_changed || return 0
  step go-test backend go test -p 4 ./... || return 1
  # Race tests when the branch touches concurrency (same pattern as scripts/ci-changes.sh).
  [ -n "$FULL" ] && git diff -U0 origin/main...HEAD -- 'backend/*.go' |
    grep -vE '^(\+\+\+|---) ' | grep -qE '^[+-].*(\.Go\(|\bgo (func\b|[A-Za-z_.]+\()|\bchan\b|\bsync\.|\batomic\.|\berrgroup\b|context\.With|\.Parallel\()' || return 0
  step race backend go test -p 4 -race -short -timeout 5m '-gcflags=modernc.org/sqlite/...=-race=false' ./...
}
t_fe() {
  if [ -n "$FULL" ]; then step vitest frontend bunx vitest run --maxWorkers=8 && step build frontend bun run build; return; fi
  [ ${#src[@]} -eq 0 ] || step vitest frontend bunx vitest related --run "${src[@]}"
}
t_e2e() {
  if [ -n "$FULL" ]; then step e2e frontend bun run e2e -- --retries=1; return; fi
  [ ${#SPECS[@]} -eq 0 ] || step e2e frontend bun run e2e -- "${SPECS[@]}"
}

SPECS=("$@"); start=$SECONDS
echo "check${FULL:+ --full of $(git rev-parse --short HEAD)} since $BASE, logs in $LOG"
if all s_harness s_go s_fe && all t_go t_fe t_e2e; then
  echo "check: PASS in $((SECONDS - start))s"
  [ ! -e "$LOG/flaky" ] || echo "FLAKY e2e (named above): passed only on the retry. Fix its root cause in a fix/ branch now."
  ls "$LOG"/*.log >/dev/null 2>&1 || echo "(no check applies to what changed)"
else echo "check: FAIL in $((SECONDS - start))s"; exit 1; fi
