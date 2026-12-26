package agent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

func repeatOf(food, session int64) planning.Issue {
	slot := int64(3)
	return planning.Issue{
		Rule: "H8", Code: planning.CodeVarietyRepeat, Severity: planning.SeverityViolation,
		Date: "2030-01-07", SlotID: &slot, SessionID: &session, Params: map[string]any{"food_id": food},
	}
}

func acceptedOf(issues ...planning.Issue) acceptedBy {
	acc := planning.Accepted{}
	for _, is := range issues {
		a := planning.Accept(is)
		acc[a.Key] = a
	}
	return func(planning.Issue) planning.Accepted { return acc }
}

// The user accepted a repeated dish on Monday dinner. A change that gives
// that meal's batch a new id leaves the same break open: the guard does not
// take it for a problem the change opened. Without the acceptance it does
// (the issue has a new key), and a break the user did not accept stays new.
func TestNewHard_AcceptedBreakIsAlreadyOpen(t *testing.T) {
	before := planning.Evaluation{Issues: []planning.Issue{repeatOf(12, 40)}}
	after := planning.Evaluation{Issues: []planning.Issue{repeatOf(12, 41)}}
	acc := acceptedOf(repeatOf(12, 40))

	assert.Len(t, newHard(before, after, nil), 1, "not accepted: a new problem")
	assert.Empty(t, newHard(before, after, acc), "accepted and unchanged: already open")

	other := planning.Evaluation{Issues: []planning.Issue{repeatOf(12, 41), repeatOf(13, 42)}}
	hard := newHard(before, other, acc)
	require.Len(t, hard, 1, "another dish is the change's own problem")
	assert.EqualValues(t, 13, hard[0].Params["food_id"])

	assert.Len(t, newHard(planning.Evaluation{}, after, acc), 1,
		"a break that was closed and opens again is new: the acceptance was for the earlier one")
}

// The issues a write reports to the model leave out a break that is
// accepted and within what was accepted; one past it is still reported.
func TestDeltaOf_AcceptedBreakIsNotReportedAgain(t *testing.T) {
	cooks := func(n int) planning.Issue {
		return planning.Issue{
			Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation,
			Date: "2030-01-07", Params: map[string]any{"count": n, "max": 1},
		}
	}
	acc := acceptedOf(cooks(3))

	res := deltaOf(issueMap([]planning.Issue{cooks(2)}), issueMap([]planning.Issue{cooks(3)}), acc)
	assert.NotContains(t, res, "worsened", "within what was accepted")
	assert.Contains(t, deltaOf(issueMap([]planning.Issue{cooks(2)}), issueMap([]planning.Issue{cooks(3)}), nil), "worsened")
	assert.Contains(t, deltaOf(issueMap([]planning.Issue{cooks(3)}), issueMap([]planning.Issue{cooks(4)}), acc), "worsened",
		"worse than accepted")
}

// A call that touches two weeks: each week's acceptances cover that week
// only. A rule of the whole week has no date in its key, so the same dish
// too often next week is not covered by this week's acceptance.
func TestAcceptedIn_KeepsEachWindowApartAndFailsClosed(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	w1 := window.Window{Start: day("2030-01-05"), End: day("2030-01-11")}
	w2 := window.Window{Start: day("2030-01-12"), End: day("2030-01-18")}
	often := planning.Issue{Rule: "S8", Code: planning.CodeDishRepeats, Severity: planning.SeveritySoft, Params: map[string]any{"food_id": int64(12), "meals": 4, "max": 3}}
	cooks := func(date string) planning.Issue {
		return planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Date: date, Params: map[string]any{"count": 2, "max": 1}}
	}
	svc := Services{Accepted: func(_ context.Context, start time.Time) (planning.Accepted, error) {
		acc := planning.Accepted{}
		for _, is := range map[string][]planning.Issue{"2030-01-05": {cooks("2030-01-07")}, "2030-01-12": {often, cooks("2030-01-14")}}[start.Format(time.DateOnly)] {
			acc[planning.AcceptKey(is)] = planning.Accept(is)
		}
		return acc, nil
	}}
	acc := acceptedIn(context.Background(), svc, w1, w2)
	assert.True(t, acc(cooks("2030-01-07")).Covers(cooks("2030-01-07")))
	assert.True(t, acc(cooks("2030-01-14")).Covers(cooks("2030-01-14")))
	assert.False(t, acc(often).Covers(often), "accepted in the second week only: the first week's rule is not covered")
	assert.True(t, acceptedIn(context.Background(), svc, w2)(often).Covers(often))
	assert.False(t, acc(cooks("2030-02-01")).Covers(cooks("2030-02-01")), "a date outside both windows")
	assert.Nil(t, acceptedIn(context.Background(), Services{}, w1), "no reader: nothing is accepted")
	svc.Accepted = func(context.Context, time.Time) (planning.Accepted, error) { return nil, errors.New("down") }
	assert.Nil(t, acceptedIn(context.Background(), svc, w1), "a failed read accepts nothing")
}
