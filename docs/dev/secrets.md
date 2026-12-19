# Secret prevention

No key, token, password, private key, `secret.key`, `.env` or credential-carrying DB may land in any branch, commit, tag, commit message, ref name or PR/issue text of this public repo.

**Design.** Secrets are caught by scanners, never by guessing intent from command text. Local layers stop every *accidental* route (a key in a file, a message, a PR body, a stash or odd ref pushed); a determined local actor can always get past a local hook, so the server side decides: **GitHub push protection** (no local actor can switch it off), the CI scan from `main` (CI runs after the push, so it detects, it cannot keep a secret out), and the ruleset (code-owner review for every secret-prevention file, required checks). **Preventive** (before anything leaves the machine): 1, 2, 5, 6 and push protection. **Detective:** 3, 4.

1. **Pre-commit and commit-msg (prek):** gitleaks over the staged diff and the message, blocked file names (`.env*`, keys, DB files), and `scripts/check-db-secrets.py` on every staged blob (raw credential patterns from `scripts/secret-patterns.txt`, SQLite magic, archives and unknown binaries unless content-pinned in `scripts/binary-allowlist.txt`).
2. **Pre-push** (`scripts/pre-push-hook.sh`, installed by `scripts/install-hooks.sh`): `scripts/secret-guard.sh push` scans every pushed sha (stash, odd refs, merges), messages, author fields, tags and ref names, and refuses skip-ci markers.
3. **`scripts/check.sh`:** fails when the hooks are not installed.
4. **CI `secrets.yml`:** full-history gitleaks and the same file, message and ref checks on every PR, on `main` and on tags. `ci.yml` (job `guard-selftest`) replays every known bypass with fake keys (`scripts/secret-guard-selftest.sh`) when a guard file changes, and on `main`. The required check is `scan (trusted)`: the `pull_request_target` run, which uses `main`'s workflow, scripts and configs, so a branch cannot weaken it.
5. **Claude Code hook** `block-hook-bypass.js` (exact commands, no text matching): skipping git hooks, `--admin`, approving a PR, any `gh api` write, gists, and credentials or unreadable bodies in `gh pr|issue|release` text. It protects no files.
6. **Scanners never trust the scanned branch:** configs come from this checkout (`main` in CI), `gitleaks:allow` comments and attributes are ignored.

Every secret-prevention file (`scripts/secret-guard-files.txt`) is under `.github/CODEOWNERS` (the self-test checks it), so changing one needs the owner's review. **Ruleset (owner setting):** `main` only through a squash-merged PR, no bypass actors, 0 approvals plus code-owner review, three required status checks: `CI`, `scan (trusted)` and `PR text follows the template` (a check that `[skip ci]` skips stays pending and blocks the merge), stale approvals dismissed on push, no force pushes or deletions.

Never bypass a hook. If a scan fires: stop, remove the value from the commit (and from history if committed), rotate the credential, and never allowlist a real secret in `.gitleaks.toml`, `.gitleaksignore` or `scripts/binary-allowlist.txt` (those are for reviewed false positives only). Fixture DBs must be built without real settings and `VACUUM`ed.

## Known vulnerabilities

A known vulnerability fails CI (job `audit`: on `main`, and on PRs that change dependencies): `govulncheck` (reachable Go code), `bun audit` at high or above (`scripts/check-audit.sh`; an advisory that cannot be fixed yet goes in `scripts/audit-ignore.txt` with an expiry date and a reason), and CodeQL reports SSRF/XSS/injection findings on `main`. `health.yml` runs the first two weekly on `main` and opens an issue. Fix by upgrading. Without a fix: a frontend advisory goes in `scripts/audit-ignore.txt` only; a Go one is handled in code (refuse the input) and gets a note in `docs/factory/known-issues/`.
