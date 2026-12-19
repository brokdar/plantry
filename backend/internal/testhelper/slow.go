package testhelper

import "testing"

// Slow skips t under -short. The race run uses -race -short and the no-race run
// runs everything, so a slow single-goroutine test still runs once per check. The reason says why the test costs this much and why it
// cannot be faster; every Slow test is listed in test-budget.json.
func Slow(t testing.TB, reason string) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow, runs without -short: " + reason)
	}
}
