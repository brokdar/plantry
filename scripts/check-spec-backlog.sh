#!/usr/bin/env bash
# Spec backlog stays honest (docs/factory/CORRECTNESS.md "Spec and code agree").
#
# A spec test the code does not meet yet builds only under its own tag,
# `//go:build spectest && backlog_<rule>`, and names its open issue on a
# `// Backlog: #N` line. This check fails when such a file has no issue line,
# when the tag is not a backlog_ tag (cc22 sat unnoticed after its API shipped),
# or, with --issues (CI, or locally when gh works), when the issue is closed.
#
#   scripts/check-spec-backlog.sh            # file rules only (check.sh, offline)
#   scripts/check-spec-backlog.sh --issues   # plus: every named issue is open
#   scripts/check-spec-backlog.sh --tags     # print the backlog tags, one per line
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
fail=0
tags=()
while IFS= read -r f; do
  build="$(head -1 "$f")"
  extra="$(printf '%s' "$build" | sed -E 's#^//go:build spectest( && )?##')"
  [ -z "$extra" ] && continue
  rel="${f#"$ROOT"/}"
  if ! printf '%s' "$extra" | grep -qE '^backlog_[a-z0-9_]+$'; then
    echo "spec-backlog: $rel: build tag '$extra' is not one backlog_<rule> tag; a spec test either runs or is a backlog item"
    fail=1; continue
  fi
  issue="$(grep -oE '^// Backlog: #[0-9]+' "$f" | grep -oE '[0-9]+' | head -1)"
  if [ -z "$issue" ]; then
    echo "spec-backlog: $rel: no '// Backlog: #N' line naming the open issue"
    fail=1; continue
  fi
  tags+=("$extra")
  if [ "${1:-}" = --issues ]; then
    state="$(gh issue view "$issue" --json state --jq .state 2>/dev/null || echo UNKNOWN)"
    if [ "$state" != OPEN ]; then
      echo "spec-backlog: $rel: issue #$issue is $state; make the test pass and drop the tag, or reopen the issue"
      fail=1
    fi
  fi
done < <(grep -rlE '^//go:build spectest' "$ROOT/backend" --include='*_test.go')
if [ "${1:-}" = --tags ]; then printf '%s\n' "${tags[@]}" | sort -u; fi
exit $fail
