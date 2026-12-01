// Package testintegrity finds tests a change weakened (docs/factory/CORRECTNESS.md
// "The verifier is protected"): a deleted test, fewer assertions, an exact
// assertion swapped for a weaker one, an added skip, a wider tolerance, a
// changed golden file. Each finding must be explained by a commit trailer
// `Test-change: <test or path> — <reason>`, which the reviewer judges.
//
// Tests and helpers (any top-level function taking a *testing.T) are compared
// alike; only Test* functions count for the fails-before check. Assertions are
// assert.* and require.* calls and t.Error*/Fatal*/Fail* on the *testing.T
// parameter; table rows are the elements of slice, array and map literals.
//
// It also lists the tests a change added or edited (table rows included), which
// the fails-before check runs on the merge-base (cmd/test-integrity).
package testintegrity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Test is what a Go test function checks.
type Test struct {
	Name    string
	Dir     string // repo-relative directory, so equal names in two packages differ
	File    string
	IsTest  bool      // a Test* function (else a helper taking a *testing.T)
	Asserts int       // assert.*, require.*, and t.Error*, t.Fatal*, t.Fail* on the *testing.T parameter
	Rows    int       // elements of the slice, array and map literals in the body (table rows)
	Exact   int       // the exact ones among them (Equal, Len, ErrorIs, ...)
	Skips   int       // t.Skip*
	Deltas  []float64 // literal tolerances of InDelta / InEpsilon, in order
	Hash    string    // of the printed body: an edited test (a new table row) changes it
	Tags    []string  // the file's //go:build tags (spectest, backlog_pl3): needed to run it
}

// Key identifies a test across files of one package.
func (t Test) Key() string { return t.Dir + "." + t.Name }

// Finding is one weakened check.
type Finding struct {
	Key  string // Dir.Name of a Go test, else the file path
	Name string // the test name or the file path, as a trailer names it
	What string
}

func (f Finding) String() string { return f.Key + ": " + f.What }

var exact = map[string]bool{
	"Equal": true, "Equalf": true, "EqualValues": true, "EqualValuesf": true, "Exactly": true,
	"JSONEq": true, "YAMLEq": true, "ElementsMatch": true, "ElementsMatchf": true, "Len": true, "Lenf": true,
	"ErrorIs": true, "ErrorIsf": true, "ErrorAs": true, "EqualError": true, "Same": true, "InDelta": true,
	"InDeltaf": true, "InEpsilon": true, "Nil": true, "Empty": true, "False": true, "Zero": true,
}

// ParseGo returns the top-level functions of one _test.go file that take a
// *testing.T: tests and helpers alike (a weakened helper weakens every test
// that calls it).
func ParseGo(file string, src []byte) ([]Test, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	var out []Test
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil {
			continue
		}
		names, ok := tParams(fn)
		if !ok {
			continue
		}
		t := Test{
			Name: fn.Name.Name, Dir: path.Dir(file), File: file, Tags: buildTags(src),
			IsTest: strings.HasPrefix(fn.Name.Name, "Test") && fn.Type.Params.NumFields() == 1,
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok {
				switch lit.Type.(type) {
				case *ast.ArrayType, *ast.MapType:
					t.Rows += len(lit.Elts)
				}
				return true
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			recv, _ := sel.X.(*ast.Ident)
			if recv == nil {
				return true
			}
			name := sel.Sel.Name
			switch {
			case recv.Name == "assert" || recv.Name == "require":
				t.Asserts++
				if exact[name] {
					t.Exact++
				}
				if (name == "InDelta" || name == "InEpsilon") && len(call.Args) >= 4 {
					t.Deltas = append(t.Deltas, literal(call.Args[3]))
				}
			case !names[recv.Name]:
			case strings.HasPrefix(name, "Skip"):
				t.Skips++
			case name != "Failed" && (strings.HasPrefix(name, "Error") || strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Fail")):
				t.Asserts++
				t.Exact++ // a hand-written comparison: count it as exact
			}
			return true
		})
		var b strings.Builder
		if err := printer.Fprint(&b, fset, fn.Body); err != nil {
			return nil, fmt.Errorf("print %s.%s: %w", file, t.Name, err)
		}
		sum := sha256.Sum256([]byte(b.String()))
		t.Hash = hex.EncodeToString(sum[:8])
		out = append(out, t)
	}
	return out, nil
}

var buildLine = regexp.MustCompile(`(?m)^//go:build (.+)$`)

// buildTags lists the positive tags of a file's //go:build line.
func buildTags(src []byte) []string {
	m := buildLine.FindSubmatch(src)
	if m == nil {
		return nil
	}
	var tags []string
	for _, w := range regexp.MustCompile(`!?[A-Za-z0-9_.]+`).FindAllString(string(m[1]), -1) {
		if !strings.HasPrefix(w, "!") {
			tags = append(tags, w)
		}
	}
	return tags
}

func isTPtr(e ast.Expr) bool {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "T" {
		return false
	}
	pkg, _ := sel.X.(*ast.Ident)
	return pkg != nil && pkg.Name == "testing"
}

// tParams names the *testing.T parameters of fn and of the function literals in
// its body (a subtest's own t), and reports whether fn takes one at all. Only a
// call on one of those names is a t.Error, t.Fatal or t.Skip.
func tParams(fn *ast.FuncDecl) (map[string]bool, bool) {
	names := map[string]bool{}
	has := false
	add := func(ft *ast.FuncType) {
		for _, p := range ft.Params.List {
			if !isTPtr(p.Type) {
				continue
			}
			has = true
			for _, n := range p.Names {
				names[n.Name] = true
			}
		}
	}
	add(fn.Type)
	if !has {
		return nil, false
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok {
			add(lit.Type)
		}
		return true
	})
	return names, true
}

// literal is a numeric literal's value, else -1 (an expression: not compared).
func literal(e ast.Expr) float64 {
	if b, ok := e.(*ast.BasicLit); ok {
		if v, err := strconv.ParseFloat(b.Value, 64); err == nil {
			return v
		}
	}
	return -1
}

// CompareGo reports what got weaker from the old tests to the new ones.
func CompareGo(old, cur []Test) []Finding {
	byKey := map[string]Test{}
	for _, t := range cur {
		byKey[t.Key()] = t
	}
	var out []Finding
	for _, o := range old {
		n, ok := byKey[o.Key()]
		f := func(what string) { out = append(out, Finding{Key: o.Key(), Name: o.Name, What: what}) }
		if !ok {
			f("test deleted")
			continue
		}
		if n.Asserts < o.Asserts {
			f(fmt.Sprintf("assertions %d -> %d", o.Asserts, n.Asserts))
		} else if n.Exact < o.Exact {
			f(fmt.Sprintf("exact assertions %d -> %d (an Equal or Len became a weaker check)", o.Exact, n.Exact))
		}
		if n.Rows < o.Rows {
			f(fmt.Sprintf("table rows %d -> %d", o.Rows, n.Rows))
		}
		if n.Skips > o.Skips {
			f("skip added")
		}
		for i := range min(len(o.Deltas), len(n.Deltas)) {
			if o.Deltas[i] >= 0 && n.Deltas[i] > o.Deltas[i] {
				f(fmt.Sprintf("tolerance %g -> %g", o.Deltas[i], n.Deltas[i]))
			}
		}
	}
	return out
}

// ChangedGo lists the new Test* functions (helpers do not count) that were added, whose body changed, or whose
// build tags changed (a backlog_ tag dropped: the rule now runs).
func ChangedGo(old, cur []Test) []Test {
	hash := map[string]string{}
	for _, t := range old {
		hash[t.Key()] = t.Hash + strings.Join(t.Tags, ",")
	}
	var out []Test
	for _, t := range cur {
		if !t.IsTest {
			continue
		}
		if h, ok := hash[t.Key()]; !ok || h != t.Hash+strings.Join(t.Tags, ",") {
			out = append(out, t)
		}
	}
	return out
}

var (
	tsSkip  = regexp.MustCompile(`\b(test|it|describe)\.(skip|only|fixme)\b|\btest\.fixme\(`)
	tsExpec = regexp.MustCompile(`\bexpect(\.soft)?\(`)
	tsExact = regexp.MustCompile(`\.(toEqual|toStrictEqual|toBe|toHaveLength|toHaveText|toHaveValue|toHaveCount|toHaveURL)\(`)
)

// CompareTS reports what got weaker in one vitest or Playwright file.
func CompareTS(file, old, cur string) []Finding {
	var out []Finding
	f := func(what string) { out = append(out, Finding{Key: file, Name: file, What: what}) }
	if a, b := len(tsSkip.FindAllString(old, -1)), len(tsSkip.FindAllString(cur, -1)); b > a {
		f(fmt.Sprintf("skip/only/fixme %d -> %d", a, b))
	}
	if a, b := len(tsExpec.FindAllString(old, -1)), len(tsExpec.FindAllString(cur, -1)); b < a {
		f(fmt.Sprintf("expects %d -> %d", a, b))
	} else if a, b := len(tsExact.FindAllString(old, -1)), len(tsExact.FindAllString(cur, -1)); b < a {
		f(fmt.Sprintf("exact matchers %d -> %d (a toEqual or toHaveText became a weaker check)", a, b))
	}
	return out
}

// IsGolden reports whether a path is a golden or snapshot file.
func IsGolden(p string) bool {
	return strings.Contains(p, "/__snapshots__/") || (strings.Contains(p, "/testdata/") && strings.Contains(path.Base(p), "golden"))
}

var trailer = regexp.MustCompile(`(?m)^Test-change:\s*(\S+)\s*(?:—|-|:)\s*(.{10,})$`)

// Unexplained drops the findings a commit message explains: a line
// `Test-change: <name or path> — <reason of at least 10 characters>`. A bare
// test name explains a finding only when no other finding (another package) has
// that name; otherwise the trailer names the Dir.Name key.
func Unexplained(fs []Finding, messages string) []Finding {
	ok := map[string]bool{}
	for _, m := range trailer.FindAllStringSubmatch(messages, -1) {
		ok[m[1]] = true
	}
	var out []Finding
	for _, f := range fs {
		if !ok[f.Key] && (!ok[f.Name] || ambiguous(fs, f)) {
			out = append(out, f)
		}
	}
	return out
}

// ambiguous reports whether another finding has the same name under a different key.
func ambiguous(fs []Finding, f Finding) bool {
	for _, g := range fs {
		if g.Name == f.Name && g.Key != f.Key {
			return true
		}
	}
	return false
}

// TrailerName is what a Test-change trailer should name for f: the bare name,
// or the Dir.Name key when another finding shares the name.
func TrailerName(fs []Finding, f Finding) string {
	if ambiguous(fs, f) {
		return f.Key
	}
	return f.Name
}
