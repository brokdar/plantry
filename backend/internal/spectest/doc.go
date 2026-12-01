// Package spectest holds the spec-derived property tests of the assistant
// (docs/BEHAVIOUR_SPEC.md, the cumulative behaviour spec). Every test names the
// spec rule it checks. They build with the tag `spectest`:
//
//	go test -tags spectest ./internal/spectest/ -run <Rule>
//
// CI runs the whole package (backend.yml, job spectest). A rule the code does
// not meet yet is a backlog item: its test sits in its own file under
// `//go:build spectest && backlog_<rule>` with a `// Backlog: #N` line naming
// the open issue (scripts/check-spec-backlog.sh). CI fails when a backlog test
// passes or its issue is closed, so the PR that ships a rule drops its tag.
//
// The tests are the oracle for the assistant's behaviour
// (docs/factory/CORRECTNESS.md): change one only with the spec, in the same PR,
// with a Test-change trailer (scripts/test-integrity.go).
package spectest
