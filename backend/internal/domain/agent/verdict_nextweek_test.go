package agent_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// A write dated in the week after the chat window is judged over both
// windows. The days of that next week keep their issues: each is judged as
// the plan page judges it, never as fine because only the chat window's
// issues were read.
func TestEvalWindows_DaysOfTheNextWeekKeepTheirVerdict(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.withMacros()
	// The chat is on the week before the fixture week, which so is the next one.
	chat := window.Window{Start: planStart.AddDate(0, 0, -7), End: planStart.AddDate(0, 0, -1)}
	next := window.Window{Start: planStart, End: planStart.AddDate(0, 0, 6)}

	days, err := agent.DayVerdictsOver(e.ctx, agent.Services{State: testsvc.PlanState(e.db)}, chat, next)
	require.NoError(t, err)

	off := 0
	for _, d := range e.board().Days {
		if d.Verdict == nil {
			continue
		}
		got, ok := days[d.Date.Format(time.DateOnly)]
		require.True(t, ok, "%s is judged", d.Date.Format(time.DateOnly))
		assert.Equal(t, d.Verdict.State, got.State, d.Date.Format(time.DateOnly))
		assert.Equal(t, d.Verdict.Figures[0].State, got.Figures[0].State, d.Date.Format(time.DateOnly))
		if d.Verdict.State == planning.VerdictOff {
			off++
		}
	}
	require.NotZero(t, off, "the fixture week has days that are off")
}
