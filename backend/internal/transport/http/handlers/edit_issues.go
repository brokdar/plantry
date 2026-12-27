package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// issueReader is the subset of planview.Service the check of a hand edit
// uses: the board's issues of the plan windows holding the dates, by window
// start, and the plates on each date.
type issueReader interface {
	WindowIssues(ctx context.Context, dates []time.Time, today time.Time) (map[time.Time][]planning.Issue, error)
	PlateDays(ctx context.Context, dates []time.Time) (map[string]int, error)
}

// EditCheck runs the plan check around a hand edit, so its response says
// which rules the edit broke. It reports only: the edit is saved as before.
// A nil *EditCheck checks nothing and the response has no `issues`.
type EditCheck struct {
	view issueReader
	now  func() time.Time
	// accepts knows the breaks the user accepted; nil: none.
	accepts issueAccepter
}

// WithAccepted makes the check leave out what the user accepted: a break
// that is accepted and did not get worse is not reported again, and an
// acceptance whose break the edit closed is deleted.
func (c *EditCheck) WithAccepted(a issueAccepter) *EditCheck {
	c.accepts = a
	return c
}

// NewEditCheck creates the check over the board's read model; now is the
// clock "today" comes from when the request names none.
func NewEditCheck(view issueReader, now func() time.Time) *EditCheck {
	return &EditCheck{view: view, now: now}
}

// editIssues is the `issues` object of a hand edit's response: the issues
// the board shows (hard and soft, as GET /api/plan sends them) that the edit
// opened or made worse. Checked is false when the plan could not be read
// around the edit; the lists are then empty and say nothing.
type editIssues struct {
	New      []planning.Issue `json:"new"`
	Worsened []planning.Issue `json:"worsened"`
	Checked  bool             `json:"checked"`
}

// run runs op and returns the issues it opened or made worse in the plan
// windows holding dates. With a dryRunner and ?dry_run=1 op and the check
// after it run in a unit of work that is rolled back, so the answer is what
// the edit would do. An empty cell is not reported: emptying it is the edit,
// nor is a break the user accepted that the edit left as it was.
func (c *EditCheck) run(r *http.Request, d dryRunner, dates []time.Time, op func(ctx context.Context) error) (*editIssues, error) {
	out := &editIssues{New: []planning.Issue{}, Worsened: []planning.Issue{}}
	exec := func(fn func(ctx context.Context) error) error {
		if d == nil {
			return fn(r.Context())
		}
		return orDryRun(r, d, fn)
	}
	if c == nil {
		return nil, exec(op)
	}
	if len(dates) == 0 {
		return out, exec(op)
	}
	n := c.now()
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	if t, err := time.Parse(time.DateOnly, r.URL.Query().Get("today")); err == nil {
		today = t
	}
	before, readErr := c.view.WindowIssues(r.Context(), dates, today)
	var platesBefore, platesAfter map[string]int
	if readErr == nil {
		platesBefore, readErr = c.view.PlateDays(r.Context(), dates)
	}
	var after map[time.Time][]planning.Issue
	accepted := map[time.Time]planning.Accepted{}
	err := exec(func(ctx context.Context) error {
		if err := op(ctx); err != nil {
			return err
		}
		if readErr == nil {
			after, readErr = c.view.WindowIssues(ctx, dates, today)
		}
		if readErr == nil {
			platesAfter, readErr = c.view.PlateDays(ctx, dates)
		}
		// Inside the unit of work, so a dry run deletes no acceptance.
		for start := range after {
			if c.accepts == nil || readErr != nil {
				break
			}
			accepted[start], readErr = c.accepts.Settle(ctx, start, before[start], after[start])
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if readErr != nil {
		slog.WarnContext(r.Context(), "plan.edit.check failed", "error", readErr)
		return out, nil
	}
	out.Checked = true
	for _, start := range slices.SortedFunc(maps.Keys(after), time.Time.Compare) {
		diff := accepted[start].Diff(before[start], after[start])
		for _, is := range diff.New {
			// A day left with an empty meal is told when the edit took a meal
			// off it (a removal, a move or swap away), not while it is filled.
			lost := platesAfter[is.Date] < platesBefore[is.Date]
			if is.Code != planning.CodeMissingPlate && (lost || !planning.IsOpenDay(is)) {
				out.New = append(out.New, is)
			}
		}
		for _, ch := range diff.Worsened {
			out.Worsened = append(out.Worsened, ch.After)
		}
	}
	return out, nil
}

// writeEdited writes v, a JSON object, with the edit's issues as its
// `issues` member; without issues (no check) it writes v alone.
func writeEdited(w http.ResponseWriter, status int, v any, is *editIssues) {
	if is == nil {
		writeJSON(w, status, v)
		return
	}
	body, err := json.Marshal(v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error.internal")
		return
	}
	issues, err := json.Marshal(is)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "error.internal")
		return
	}
	body = bytes.TrimSuffix(body, []byte("}"))
	if len(body) > 1 {
		body = append(body, ',')
	}
	body = append(append(append(body, `"issues":`...), issues...), "}\n"...)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
