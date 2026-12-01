// Command test-integrity guards the tests that judge a change
// (docs/factory/CORRECTNESS.md). It compares the merge-base with HEAD (commits
// only, so it judges what is pushed):
//
//	go run ./cmd/test-integrity                 # weakened tests need a Test-change trailer
//	go run ./cmd/test-integrity -fails-before   # a fix: its new or edited tests fail on the base, pass on HEAD
//
// A weakened test (deleted, fewer or weaker assertions, a skip, a wider
// tolerance, a changed golden) fails unless a commit message of the range has
// `Test-change: <TestName or path> — <reason>`; the reviewer judges the reason.
// -fails-before is the closure rule for a bug: at least one new or edited test
// reproduces it on the merge-base (a test failure, not a build failure) and
// every one passes on HEAD. HEAD is a second detached worktree, so uncommitted
// edits count for neither side; the base gets the changed test files and every
// _test.go file the range added next to them (a helper in a new file).
// A fix without a test needs `Regression-test: none — <reason>`.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/jaltszeimer/plantry/backend/internal/testintegrity"
)

func main() {
	base := flag.String("base", "", "base commit (default: merge-base of origin/main and HEAD)")
	failsBefore := flag.Bool("fails-before", false, "run the new or edited Go tests on the base (must fail) and on HEAD (must pass)")
	flag.Parse()
	if err := run(*base, *failsBefore); err != nil {
		fmt.Fprintln(os.Stderr, "test-integrity:", err)
		os.Exit(1)
	}
}

type change struct{ status, old, cur string }

func run(base string, failsBefore bool) error {
	top, err := git("", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	top = strings.TrimSpace(top)
	if base == "" {
		if base, err = git(top, "merge-base", "origin/main", "HEAD"); err != nil {
			return err
		}
		base = strings.TrimSpace(base)
	}
	changes, err := diff(top, base)
	if err != nil {
		return err
	}
	old, cur, findings, err := collect(top, base, changes)
	if err != nil {
		return err
	}
	msgs, err := git(top, "log", "--format=%B", base+"..HEAD")
	if err != nil {
		return err
	}
	if failsBefore {
		return runFailsBefore(top, base, testintegrity.ChangedGo(old, cur), addedTestFiles(changes), msgs)
	}
	bad := testintegrity.Unexplained(findings, msgs)
	for _, f := range findings {
		fmt.Println("test change:", f)
	}
	if len(bad) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("weakened tests without a reason; fix the code instead, or add a commit trailer per item\n")
	b.WriteString("(`Test-change: <name> — <why the old check was wrong>`), which the reviewer judges:\n")
	for _, f := range bad {
		fmt.Fprintf(&b, "  Test-change: %s — ?   (%s)\n", testintegrity.TrailerName(findings, f), f.What)
	}
	return fmt.Errorf("%s", b.String())
}

func diff(top, base string) ([]change, error) {
	out, err := git(top, "diff", "--name-status", "-M", base, "HEAD")
	if err != nil {
		return nil, err
	}
	var cs []change
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		switch {
		case len(f) == 3: // R100 old new
			cs = append(cs, change{f[0][:1], f[1], f[2]})
		case len(f) == 2:
			c := change{status: f[0][:1], old: f[1], cur: f[1]}
			if c.status == "A" {
				c.old = ""
			}
			if c.status == "D" {
				c.cur = ""
			}
			cs = append(cs, c)
		}
	}
	return cs, nil
}

var tsTest = regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$`)

func collect(top, base string, cs []change) (old, cur []testintegrity.Test, fs []testintegrity.Finding, err error) {
	for _, c := range cs {
		switch p := c.old + c.cur; {
		case strings.HasSuffix(p, "_test.go"):
			if c.old != "" {
				ts, err := parseAt(top, base, c.old)
				if err != nil {
					return nil, nil, nil, err
				}
				old = append(old, ts...)
			}
			if c.cur != "" {
				ts, err := parseAt(top, "HEAD", c.cur)
				if err != nil {
					return nil, nil, nil, err
				}
				cur = append(cur, ts...)
			}
		case tsTest.MatchString(p):
			if c.old == "" {
				continue
			}
			if c.cur == "" {
				fs = append(fs, testintegrity.Finding{Key: c.old, Name: c.old, What: "test file deleted"})
				continue
			}
			a, _ := git(top, "show", base+":"+c.old)
			b, _ := git(top, "show", "HEAD:"+c.cur)
			fs = append(fs, testintegrity.CompareTS(c.cur, a, b)...)
		}
		if c.old != "" && testintegrity.IsGolden(c.old) && c.status != "A" {
			fs = append(fs, testintegrity.Finding{Key: c.old, Name: c.old, What: "golden or snapshot changed"})
		}
	}
	fs = append(testintegrity.CompareGo(old, cur), fs...)
	return old, cur, fs, nil
}

func parseAt(top, rev, path string) ([]testintegrity.Test, error) {
	src, err := git(top, "show", rev+":"+path)
	if err != nil {
		return nil, err
	}
	return testintegrity.ParseGo(path, []byte(src))
}

var noTest = regexp.MustCompile(`(?m)^Regression-test:\s*none\s*(?:—|-|:)\s*.{10,}$`)

// addedTestFiles lists the _test.go files the range added.
func addedTestFiles(cs []change) []string {
	var out []string
	for _, c := range cs {
		if c.status == "A" && strings.HasSuffix(c.cur, "_test.go") {
			out = append(out, c.cur)
		}
	}
	return out
}

// processAlive reports whether a process with this pid exists (signal 0 checks
// without sending anything; EPERM means it exists under another user).
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// staleRun matches the temp dir of a run, fails-before-<pid>-<random>.
var staleRun = regexp.MustCompile(`/fails-before-(\d+)-[^/]*/`)

// removeStaleWorktrees drops the worktrees a killed run left behind. Several
// agents may run -fails-before at once in worktrees of one repository, so only
// a run whose process is gone counts as stale.
func removeStaleWorktrees(top string) {
	out, err := git(top, "worktree", "list", "--porcelain")
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(out, "\n") {
		p, ok := strings.CutPrefix(line, "worktree ")
		m := staleRun.FindStringSubmatch(p + "/")
		if !ok || m == nil {
			continue
		}
		if pid, err := strconv.Atoi(m[1]); err == nil && processAlive(pid) {
			continue
		}
		_, _ = git(top, "worktree", "remove", "--force", p)
		if dir := filepath.Dir(p); strings.HasPrefix(filepath.Base(dir), "fails-before-") {
			_ = os.RemoveAll(dir) // best effort: a stale temp dir
		}
	}
	_, _ = git(top, "worktree", "prune")
}

func runFailsBefore(top, base string, changed []testintegrity.Test, added []string, msgs string) error {
	if len(changed) == 0 {
		if noTest.MatchString(msgs) {
			fmt.Println("fails-before: no regression test (Regression-test: none, reason given)")
			return nil
		}
		return fmt.Errorf("a fix needs a Go regression test that fails on the merge-base and passes on HEAD, " +
			"or a commit trailer `Regression-test: none — <why no test can reproduce it>`")
	}
	removeStaleWorktrees(top)
	byDir := map[string][]string{}
	tags := map[string]map[string]bool{}
	files := map[string]bool{}
	for _, t := range changed {
		byDir[t.Dir] = append(byDir[t.Dir], t.Name)
		files[t.File] = true
		if tags[t.Dir] == nil {
			tags[t.Dir] = map[string]bool{}
		}
		for _, tag := range t.Tags {
			tags[t.Dir][tag] = true
		}
	}
	for _, f := range added {
		if _, ok := byDir[pathpkg.Dir(f)]; ok {
			files[f] = true
		}
	}
	tmp, err := os.MkdirTemp("", fmt.Sprintf("fails-before-%d-", os.Getpid()))
	if err != nil {
		return err
	}
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			for _, n := range []string{"base", "head"} {
				_, _ = git(top, "worktree", "remove", "--force", filepath.Join(tmp, n))
			}
			_ = os.RemoveAll(tmp) // best effort: a temp dir
			_, _ = git(top, "worktree", "prune")
		})
	}
	defer cleanup()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() {
		if _, ok := <-sig; ok {
			cleanup()
			os.Exit(130)
		}
	}()
	wt := filepath.Join(tmp, "base")
	if _, err := git(top, "worktree", "add", "--detach", "--quiet", wt, base); err != nil {
		return err
	}
	headWt := filepath.Join(tmp, "head")
	if _, err := git(top, "worktree", "add", "--detach", "--quiet", headWt, "HEAD"); err != nil {
		return err
	}
	for f := range files {
		src, err := git(top, "show", "HEAD:"+f)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(wt, f)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(wt, f), []byte(src), 0o644); err != nil {
			return err
		}
	}
	dirs := make([]string, 0, len(byDir))
	for d := range byDir {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	// At least one new or edited test reproduces the bug (a test failure on the
	// merge-base, not a build failure) and every one passes on HEAD; the others
	// are extra cases that may pass on the base.
	var problems, notes []string
	reproduced := 0
	for _, d := range dirs {
		names := byDir[d]
		var ts []string
		for tag := range tags[d] {
			ts = append(ts, tag)
		}
		sort.Strings(ts)
		before, _ := goTest(wt, d, names, ts)
		after, afterErr := goTest(headWt, d, names, ts)
		buildFail := strings.Contains(before, "[build failed]") || strings.Contains(before, "[setup failed]")
		for _, n := range names {
			switch {
			case strings.Contains(after, "--- FAIL: "+n+" "):
				problems = append(problems, fmt.Sprintf("%s.%s: fails on HEAD", d, n))
			case buildFail:
				notes = append(notes, fmt.Sprintf("%s.%s: its package does not build on the merge-base with it", d, n))
			case strings.Contains(before, "--- FAIL: "+n+" "):
				reproduced++
				fmt.Printf("fails-before: %s.%s fails on %s, passes on HEAD\n", d, n, base[:min(8, len(base))])
			default:
				notes = append(notes, fmt.Sprintf("%s.%s: passes on the merge-base (an extra case)", d, n))
			}
		}
		if afterErr != nil && !strings.Contains(after, "--- FAIL") {
			problems = append(problems, fmt.Sprintf("%s: go test on HEAD failed: %s", d, lastLines(after, 5)))
		}
	}
	for _, n := range notes {
		fmt.Println("fails-before:", n)
	}
	if reproduced == 0 {
		problems = append(problems, "no new or edited test fails on the merge-base, so none reproduces the bug "+
			"(keep the test to code the base has, or add `Regression-test: none — <why no test can>`)")
	}
	if len(problems) > 0 {
		return fmt.Errorf("regression tests do not prove the fix:\n  %s", strings.Join(problems, "\n  "))
	}
	return nil
}

// goTest runs the named tests of one package (dir is repo-relative, under backend/).
func goTest(root, dir string, names, tags []string) (string, error) {
	pkg := "./" + strings.TrimPrefix(strings.TrimPrefix(dir, "backend"), "/")
	args := []string{"test", pkg, "-run", "^(" + strings.Join(names, "|") + ")$", "-v"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = filepath.Join(root, "backend")
	cmd.Env = append(os.Environ(), "GOWORK=off")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

func lastLines(s string, n int) string {
	l := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(l[max(0, len(l)-n):], " | ")
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}
