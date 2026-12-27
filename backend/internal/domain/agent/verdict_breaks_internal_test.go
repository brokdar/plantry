package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planview"
)

// The model reads the page's verdict: a week with an open break of another
// hard rule is off, one not judged as a whole is unjudged, and a kept break
// makes a fitting week "kept". The plan state's line stays about calories
// and macros, which the breaks do not change.
func TestVerdictOf_BreaksAndUnjudgedDays(t *testing.T) {
	t.Parallel()
	kcal := planning.Figure{Quantity: planning.QuantityKcal, State: planning.FigureOK, Value: 2000, Unit: planning.UnitKcal}
	week := func(state string, breaks, kept, unjudged int) *planning.WeekVerdict {
		return &planning.WeekVerdict{Verdict: planning.Verdict{State: state, Figures: []planning.Figure{kcal}}, Days: 6, Breaks: breaks, BreaksKept: kept, UnjudgedDays: unjudged}
	}

	broken := week(planning.VerdictOff, 2, 0, 0)
	v := verdictOf(&planview.Plan{Verdict: broken})
	assert.Equal(t, "off", v.State)
	assert.Equal(t, 2, v.Breaks)
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: fits.\n", verdictLine(broken, 0))
	assert.True(t, figuresFit(*broken))

	kept := week(planning.VerdictFits, 0, 1, 0)
	assert.Equal(t, "kept", verdictOf(&planview.Plan{Verdict: kept}).State, "a kept break is not fits")
	assert.Equal(t, 1, verdictOf(&planview.Plan{Verdict: kept}).Kept)

	open := week(planning.VerdictUnjudged, 0, 0, 1)
	v = verdictOf(&planview.Plan{Verdict: open})
	assert.Equal(t, "unjudged", v.State)
	assert.Equal(t, 1, v.UnjudgedDays)
	assert.Equal(t, "The week's calories and macros, as the plan page judges them: unjudged.\n", verdictLine(open, 0))
}
