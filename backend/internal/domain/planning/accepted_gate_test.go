package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// The user cooks twice on Sunday (two pinned meals, the household allows one
// cooking time a day) and accepted it. A run keeps both meals, so the break
// is not the run's: it plans around it and saves. Without the acceptance the
// run saves nothing, as before.
func TestService_AcceptedBreakOnKeptPlatesDoesNotStopARun(t *testing.T) {
	h2 := planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Date: sun, Params: map[string]any{"count": 2, "max": 1}}
	runs := map[string]func(e *svcEnv) int64{
		"window": func(e *svcEnv) int64 { return e.generate(e.req()) },
		"day":    func(e *svcEnv) int64 { return e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: day(sun)}) },
	}
	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			e := newSvcEnv(t)
			lunch := e.userPlate(sun, e.lunch, e.mains[5])
			dinner := e.userPlate(sun, e.dinner, e.mains[6])

			end := e.runs.end(run(e))
			require.Equal(t, airun.StatusError, end.Status, "not accepted: the open rule stops the run")
			require.Equal(t, "error.plan.hard_rule_open", end.ErrorKey)

			require.NoError(t, sqlite.NewPlanAcceptRepo(e.db).Put(e.ctx, e.start, planning.Accept(h2)))
			end = e.runs.end(run(e))
			assert.NotEqual(t, airun.StatusError, end.Status, "%s %s", end.ErrorKey, end.Notes)
			w := e.window()
			assert.Equal(t, *lunch, w[key(sun, e.lunch)], "the pinned meals stay")
			assert.Equal(t, *dinner, w[key(sun, e.dinner)])
		})
	}
}

// An acceptance covers the break as it was: a run that would leave the day
// with a third cooking time is stopped like any other.
func TestService_AcceptedBreakMadeWorseStillStopsARun(t *testing.T) {
	e := newSvcEnv(t)
	e.userPlate(sun, e.breakfast, e.mains[4])
	e.userPlate(sun, e.lunch, e.mains[5])
	e.userPlate(sun, e.dinner, e.mains[6])
	// Accepted at two cooking times; the day has three.
	h2 := planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Date: sun, Params: map[string]any{"count": 2, "max": 1}}
	require.NoError(t, sqlite.NewPlanAcceptRepo(e.db).Put(e.ctx, e.start, planning.Accept(h2)))

	end := e.runs.end(e.generate(e.req()))

	assert.Equal(t, airun.StatusError, end.Status)
	assert.Equal(t, "error.plan.hard_rule_open", end.ErrorKey)
}
