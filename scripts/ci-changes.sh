#!/usr/bin/env bash
# Which conditional CI jobs a PR needs (job `changes` in .github/workflows/ci.yml),
# as `<job>=true|false` lines. Anything but a pull request runs every job, and so
# does a change to CI itself. Run it locally with EVENT=pull_request.
set -euo pipefail
files="$(git diff --name-only origin/main...HEAD)"
if [ "${EVENT:-}" != pull_request ] || grep -qE '^(\.github/(workflows/ci\.yml|actions/)|scripts/ci-changes\.sh)' <<<"$files"; then
  printf '%s=true\n' race deps docker guard
  exit 0
fi
go="$(git diff -U0 origin/main...HEAD -- 'backend/*.go' | grep -vE '^(\+\+\+|---) ' || true)"
hit() { if grep -qE "$2" <<<"$3"; then echo "$1=true"; else echo "$1=false"; fi; }
# the same pattern as in scripts/check.sh
hit race '^[+-].*(\.Go\(|\bgo (func\b|[A-Za-z_.]+\()|\bchan\b|\bsync\.|\batomic\.|\berrgroup\b|context\.With|\.Parallel\()' "$go"
hit deps '^(backend/go\.(mod|sum)|frontend/(package\.json|bun\.lock)|scripts/(audit-ignore\.txt|check-audit\.sh))$' "$files"
hit docker '^(Dockerfile|docker-compose.*\.yml|\.dockerignore|backend/go\.(mod|sum)|frontend/(package\.json|bun\.lock|vite\.config\.ts))$' "$files"
hit guard '^(scripts/(secret-|check-db-secrets|binary-allowlist|gitleaks-binary|pre-push-hook|install-hooks)|\.gitleaks|prek\.toml|mise\.toml|\.claude/(hooks/|settings\.json)|\.github/(CODEOWNERS|workflows/secrets\.yml)|docs/dev/secrets\.md)' "$files"
