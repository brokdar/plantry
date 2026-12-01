# KI-4: Selecting a global-settings e2e spec pulls in most of the suite
Status: open
Decision: name exact specs; for a global-settings spec expect a long run; recorded 2026-10-31
Why: the global-settings specs change settings every other spec reads and run in their own Playwright project; selecting one of them pulls in nearly the whole suite.
Do: run the exact spec (`E2E_LANE=N bun run e2e -- <spec>`) only when you changed it; otherwise let CI run it.
Rejected: serializing them at the end of the run (CLAUDE.md anti-patterns).
