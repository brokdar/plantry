## Problem

<!-- What was wrong or missing, for whom. Link the issue (Fixes #N). -->

## Change

<!-- What the diff does. Name every behaviour change; "no behaviour change" only if true. -->

## Proof

- Repro / regression test: <!-- test name; on a fix/* branch paste the `fails-before` lines -->
- `E2E_LANE=N scripts/gate.sh --fast <specs>` tail: <!-- paste; CI runs the full suite -->
- Test changes: <!-- none, or each `Test-change:` trailer and why the old check was wrong -->
- Known issues consulted: <!-- docs/factory/known-issues/ entries, or none -->

## Is any part a workaround?

<!-- No, or: what the permanent fix is and where it is tracked. -->

### Reviewer checklist (pr-reviewer)
- [ ] Root cause, not symptom: no hardcoded data, copied fixtures or stubs standing in for real logic
- [ ] Every `Test-change:` reason holds; no check bent to pass (eval, spectest, lint, budget)
- [ ] Behaviour change and spec change in the same PR (docs/factory/CORRECTNESS.md)
- [ ] A prompt did not grow without a removal; its version was bumped
- [ ] Owner paths (.github/CODEOWNERS) touched? Then the owner approves
