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
	require.Len(t, ts, 4) // the helper is parsed too, but is no test
	assert.False(t, ts[3].IsTest)
	assert.Equal(t, Test{
		Name: "TestA", Dir: "backend/x", File: "backend/x/x_test.go", IsTest: true, Asserts: 3, Exact: 3,
		Deltas: []float64{0.01}, Hash: ts[0].Hash,
	}, ts[0])
	assert.Equal(t, 1, ts[1].Asserts)
	assert.Equal(t, 2, ts[1].Rows)
}

func TestParseGo_OnlyTheTestingTReceiverCounts(t *testing.T) {
	ts := parse(t, `package x

import "testing"

func TestR(t *testing.T) {
	err := fmt.Errorf("not an assertion")
	_ = err
	t.Run("sub", func(st *testing.T) {
		st.Fatalf("an assertion")
		if st.Failed() {
			st.Skip("later")
		}
	})
	log.Fatalf("not t")
	assert.NoError(t, err)
}
`)
	require.Len(t, ts, 1)
	assert.Equal(t, 2, ts[0].Asserts)
	assert.Equal(t, 1, ts[0].Skips)
}

func TestParseGo_HelpersAreParsedAndKeyed(t *testing.T) {
	ts := parse(t, `package x

import "testing"

func check(t *testing.T, got, want int) {
	if got != want {
		t.Errorf("got %d", got)
	}
}
func TestWithTwoParams(t *testing.T, x int) {}
func notAHelper(x int)                       {}
`)
	require.Len(t, ts, 2)
	assert.Equal(t, "backend/x.check", ts[0].Key())
	assert.False(t, ts[0].IsTest)
	assert.Equal(t, 1, ts[0].Asserts)
	assert.False(t, ts[1].IsTest) // a Test* name with another signature is no test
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

func helper(t *testing.T) {}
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
	all := parse(t, before)
	cur := append([]Test{all[0], all[1], all[3]}, moved...)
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

func TestCompareGo_TableRowsAndHelpers(t *testing.T) {
	src := func(rows, helperChecks string) string {
		return `package x

import "testing"

func TestTable(t *testing.T) {
	for _, c := range []struct{ a, b int }{` + rows + `} {
		check(t, c.a, c.b)
	}
}

func check(t *testing.T, got, want int) {
	` + helperChecks + `
}
`
	}
	full := src("{1, 1}, {2, 2}, {3, 3}", "t.Errorf(\"a\"); t.Errorf(\"b\")")
	tests := []struct {
		name string
		cur  string
		want []string
	}{
		{"same", full, nil},
		{"rows dropped", src("{1, 1}", "t.Errorf(\"a\"); t.Errorf(\"b\")"), []string{"backend/x.TestTable: table rows 3 -> 1"}},
		{"rows added", src("{1, 1}, {2, 2}, {3, 3}, {4, 4}", "t.Errorf(\"a\"); t.Errorf(\"b\")"), nil},
		{"helper weakened", src("{1, 1}, {2, 2}, {3, 3}", ""), []string{"backend/x.check: assertions 2 -> 0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, f := range CompareGo(parse(t, full), parse(t, tt.cur)) {
				got = append(got, f.String())
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestChangedGo_HelpersAreNotTests(t *testing.T) {
	old := parse(t, "package x\nfunc check(t *testing.T) { t.Error(1) }\n")
	cur := parse(t, "package x\nfunc check(t *testing.T) { t.Error(2) }\nfunc TestN(t *testing.T) {}\n")
	require.Len(t, ChangedGo(old, cur), 1)
	assert.Equal(t, "TestN", ChangedGo(old, cur)[0].Name)
}

func TestUnexplained_BareNameNeedsToBeUnambiguous(t *testing.T) {
	fs := []Finding{
		{Key: "backend/a.TestX", Name: "TestX", What: "w"},
		{Key: "backend/b.TestX", Name: "TestX", What: "w"},
		{Key: "backend/b.TestY", Name: "TestY", What: "w"},
	}
	got := Unexplained(fs, "Test-change: TestX — reason that is long\nTest-change: TestY — reason that is long\n")
	require.Len(t, got, 2)
	assert.Equal(t, "backend/a.TestX", TrailerName(fs, got[0]))
	assert.Equal(t, "TestY", TrailerName(fs, fs[2]))
	assert.Empty(t, Unexplained(fs, "Test-change: backend/a.TestX — reason that is long\nTest-change: backend/b.TestX — reason that is long\nTest-change: TestY — reason that is long"))
}
