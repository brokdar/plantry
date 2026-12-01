#!/usr/bin/env bash
# CI entry for .github/workflows/secrets.yml. Run THIS script from a checkout of
# origin/main (the trusted copy), pointing at the checkout under test:
#
#   trusted/scripts/secret-ci.sh REPO_DIR
#
# so a branch cannot weaken its own check: the scripts, .gitleaks.toml,
# .gitleaksignore and the pattern lists all come from origin/main, and REPO_DIR
# only supplies git data. Env: CI_BASE (default origin/main). A change to the
# secret-prevention files needs the owner's approval, which .github/CODEOWNERS
# and the ruleset's code-owner review enforce, not this script.
#
# CI is a DETECTIVE layer: it runs after the push. The preventive layers are the
# local prek hooks and GitHub push protection (see "Secrets" in CLAUDE.md).
set -uo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
REPO="$(cd "${1:?usage: secret-ci.sh REPO_DIR}" && pwd)"
export SECRET_GUARD_REPO="$REPO"
fail=0

bash "$ROOT/scripts/secret-guard.sh" ci || fail=1
exit $fail
