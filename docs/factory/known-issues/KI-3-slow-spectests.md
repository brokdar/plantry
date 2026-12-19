# KI-3: Two spec tests dominate the spectest time
Status: open
Decision: spectest runs in CI only (job `spectest`) until these are fast; orchestrator, 2026-12-01
Why: `go test -tags spectest ./internal/spectest/` took 77 s locally; TestSB3_AwayBoardFieldsAndProteinProrate (25 s) and TestRL1_ComparativeLighter (12 s) are half of it.
Do: profile them (`-cpuprofile`, `go tool pprof -top`) and build their fixtures once per process (testhelper.SnapshotDB); then the package can join `scripts/check.sh --full`.
Rejected: raising the job's 6 min tripwire.
