package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
)

// The model reads the state of the calories and macros, never mixed with the
// breaks of the other hard rules: those stand beside it as counts, as do the
// planned days not judged, so a week whose figures fit with an open diet
// break says "fits" with breaks 1, in get_plan and in the plan state's line.
func TestVerdictOf_BreaksAndUnjudgedDays(t *testing.T) {
	t.Parallel()
	kcal := planning.Figure{Quantity: planning.QuantityKcal, State: planning.FigureOK, Value: 2000, Unit: planning.UnitKcal}
	week := func(state string, breaks, kept, unjudged int) *planning.WeekVerdict {
		return &planning.WeekVerdict{Verdict: planning.Verdict{State: state, Figures: []planning.Figure{kcal}}, Days: 6, Breaks: breaks, BreaksKept: kept, UnjudgedDays: unjudged}
	}

	broken := week(planning.VerdictOff, 2, 0, 0)
	v := verdictOf(&planview.Plan{Verdict: broken})
	assert.Equal(t, "fits", v.State, "an open diet break is not calories off")
	assert.Equal(t, 2, v.Breaks)
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: fits.\n", verdictLine(broken, 0))
	assert.True(t, figuresFit(*broken))

	kept := week(planning.VerdictFits, 0, 1, 0)
	v = verdictOf(&planview.Plan{Verdict: kept})
	assert.Equal(t, "fits", v.State, "a kept break is no kept figure")
	assert.Equal(t, 1, v.BreaksKept)
	assert.Zero(t, v.Kept)
	assert.Contains(t, verdictLine(kept, 0), "Kept by the user: 1", "the plan state still says it is kept, not fine")

	open := week(planning.VerdictUnjudged, 0, 0, 1)
	v = verdictOf(&planview.Plan{Verdict: open})
	assert.Equal(t, "unjudged", v.State)
	assert.Equal(t, 1, v.UnjudgedDays)
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: unjudged. Planned days not judged (a meal still empty or a food without nutrition data): 1.\n", verdictLine(open, 0))
	assert.False(t, figuresFit(*open), "a week not judged as a whole does not fit")
}
