#!/usr/bin/env bash
# Frontend dependencies with a known high or critical advisory fail (bun audit;
# GitHub's Dependabot does not read bun.lock). An advisory that cannot be fixed
# yet goes into scripts/audit-ignore.txt with its reason and an expiry date
# (owner path, .github/CODEOWNERS); an expired entry fails, so nothing is
# ignored for good.
#
#   scripts/check-audit.sh          # from the repo root, after bun install
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
today="$(date +%F)"
args=()
fail=0
while read -r id expires rest; do
  case "$id" in ''|\#*) continue ;; esac
  if [ -z "$expires" ] || [ -z "$rest" ]; then
    echo "audit-ignore: '$id' needs an expiry date (YYYY-MM-DD) and a reason"; fail=1; continue
  fi
  if [[ "$expires" < "$today" ]]; then
    echo "audit-ignore: $id expired on $expires: fix it or renew the entry with a reason"; fail=1; continue
  fi
  args+=("--ignore=$id")
done < "$ROOT/scripts/audit-ignore.txt"
cd "$ROOT/frontend" && bun audit --audit-level=high "${args[@]}" || fail=1
exit $fail
