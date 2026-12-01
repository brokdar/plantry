package testintegrity

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const before = `package x

import "testing"

func TestA(t *testing.T) {
	assert.Equal(t, 5, f())
	require.Len(t, g(), 2)
	assert.InDelta(t, 1.0, h(), 0.01)
}

func TestB(t *testing.T) {
	for _, c := range []int{1, 2} {
		if f() != c {
			t.Fatalf("got %d", f())
		}
	}
}

func TestGone(t *testing.T) { assert.True(t, true) }

func helper(t *testing.T) {}
`

func parse(t *testing.T, src string) []Test {
	t.Helper()
	ts, err := ParseGo("backend/x/x_test.go", []byte(src))
	require.NoError(t, err)
	return ts
}

func TestParseGo_CountsAssertionsSkipsAndTolerances(t *testing.T) {
	ts := parse(t, before)
	require.Len(t, ts, 3) // helper is no test
	assert.Equal(t, Test{
		Name: "TestA", Dir: "backend/x", File: "backend/x/x_test.go", Asserts: 3, Exact: 3,
		Deltas: []float64{0.01}, Hash: ts[0].Hash,
	}, ts[0])
	assert.Equal(t, 1, ts[1].Asserts)
}

func TestCompareGo_FlagsEveryWeakening(t *testing.T) {
	after := `package x

import "testing"

func TestA(t *testing.T) {
	assert.NotZero(t, f())
	require.Len(t, g(), 2)
	assert.InDelta(t, 1.0, h(), 0.5)
}

func TestB(t *testing.T) {
	t.Skip("later")
	for _, c := range []int{1, 2} {
		if f() != c {
			t.Fatalf("got %d", f())
		}
	}
}
`
	got := CompareGo(parse(t, before), parse(t, after))
	var what []string
	for _, f := range got {
		what = append(what, f.String())
	}
	assert.Equal(t, []string{
		"backend/x.TestA: exact assertions 3 -> 2 (an Equal or Len became a weaker check)",
		"backend/x.TestA: tolerance 0.01 -> 0.5",
		"backend/x.TestB: skip added",
		"backend/x.TestGone: test deleted",
	}, what)
}

func TestCompareGo_AddedChecksAndMovesAreFine(t *testing.T) {
	old := parse(t, before)
	moved, err := ParseGo("backend/x/other_test.go", []byte(`package x
func TestGone(t *testing.T) { assert.True(t, true); assert.Equal(t, 1, 1) }`))
	require.NoError(t, err)
	cur := parse(t, before)[:2]
	cur = append(cur, moved...)
	assert.Empty(t, CompareGo(old, cur))
}

func TestChangedGo_NewTestsAndNewTableRows(t *testing.T) {
	after := before + `
func TestNew(t *testing.T) { assert.Equal(t, 1, f()) }
`
	rows := `package x

import "testing"

func TestB(t *testing.T) {
	for _, c := range []int{1, 2, 3} {
		if f() != c {
			t.Fatalf("got %d", f())
		}
	}
}
`
	names := func(ts []Test) (out []string) {
		for _, x := range ts {
			out = append(out, x.Name)
		}
		return out
	}
	assert.Equal(t, []string{"TestNew"}, names(ChangedGo(parse(t, before), parse(t, after))))
	assert.Equal(t, []string{"TestB"}, names(ChangedGo(parse(t, before), parse(t, rows))))
}

func TestCompareTS(t *testing.T) {
	old := `test('a', async () => { expect(x).toEqual(1); await expect(page.getByText('y')).toHaveText('y') })`
	weaker := `test.skip('a', async () => { expect(x).toBeTruthy(); await expect(page.getByText('y')).toBeVisible() })`
	got := CompareTS("frontend/e2e/a.spec.ts", old, weaker)
	require.Len(t, got, 2)
	assert.Equal(t, "skip/only/fixme 0 -> 1", got[0].What)
	assert.Contains(t, got[1].What, "exact matchers 2 -> 0")
	assert.Empty(t, CompareTS("f.test.ts", old, old+` expect(z).toBe(2)`))
}

func TestIsGolden(t *testing.T) {
	assert.True(t, IsGolden("backend/cmd/plantry/testdata/report.golden.md"))
	assert.True(t, IsGolden("frontend/src/__snapshots__/x.snap"))
	assert.False(t, IsGolden("backend/cmd/plantry/testdata/seed.json"))
}

func TestUnexplained_TrailerNamesTestOrPath(t *testing.T) {
	fs := []Finding{
		{Key: "backend/x.TestA", Name: "TestA", What: "w"},
		{Key: "backend/x.TestB", Name: "TestB", What: "w"},
		{Key: "a.spec.ts", Name: "a.spec.ts", What: "w"},
	}
	msg := "fix: thing\n\nTest-change: TestA — the old value was the bug, see #12\nTest-change: a.spec.ts: short\n"
	got := Unexplained(fs, msg)
	require.Len(t, got, 2) // the a.spec.ts reason is under 10 characters
	assert.Equal(t, "TestB", got[0].Name)
	assert.Equal(t, "a.spec.ts", got[1].Name)
}

func TestChangedGo_DroppedBacklogTagRunsTheRule(t *testing.T) {
	body := "package x\n\nfunc TestPL3(t *testing.T) { assert.Equal(t, 1, f()) }\n"
	old, err := ParseGo("backend/s/pl3_test.go", []byte("//go:build spectest && backlog_pl3\n\n"+body))
	require.NoError(t, err)
	cur, err := ParseGo("backend/s/pl3_test.go", []byte("//go:build spectest\n\n"+body))
	require.NoError(t, err)
	assert.Equal(t, []string{"spectest", "backlog_pl3"}, old[0].Tags)
	got := ChangedGo(old, cur)
	require.Len(t, got, 1)
	assert.Equal(t, []string{"spectest"}, got[0].Tags)
}
