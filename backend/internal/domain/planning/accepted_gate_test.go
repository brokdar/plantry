package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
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
			assert.Contains(t, end.Notes, "Still open in this plan: cooking times per day (Sun).")
		})
	}
}

// A run that closes an accepted break ends its acceptance: when the same
// break opens again later it asks again.
func TestService_RunThatClosesAnAcceptedBreakEndsItsAcceptance(t *testing.T) {
	e := newSvcEnv(t)
	h2 := planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Date: sun, Params: map[string]any{"count": 2, "max": 1}}
	store := sqlite.NewPlanAcceptRepo(e.db)
	twoCooks := func() {
		lunch := e.userPlate(sun, e.lunch, e.mains[5])
		dinner := e.userPlate(sun, e.dinner, e.mains[6])
		// Unpinned, so a window generate replaces them.
		_, err := e.plates.Unlock(e.ctx, plate.RowSet{PlateIDs: []int64{lunch.ID, dinner.ID}})
		require.NoError(t, err)
	}
	accepted := func() bool {
		p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
		require.NoError(t, err)
		for _, is := range p.Issues {
			if is.Code == planning.CodeTooManyCookOccasions && is.Date == sun {
				return p.Accepted.Covers(is)
			}
		}
		t.Fatal("Sunday has no H2")
		return false
	}
	twoCooks()
	require.NoError(t, store.Put(e.ctx, e.start, planning.Accept(h2)))
	require.True(t, accepted())

	e.ok(e.generate(e.req())) // one cooking time a day again

	rows, err := store.List(e.ctx, e.start)
	require.NoError(t, err)
	assert.Empty(t, rows, "the run closed the break")

	for _, p := range e.window() {
		if p.DateString() == sun && p.SlotID != e.breakfast {
			_, err := e.plates.Delete(e.ctx, p.ID)
			require.NoError(t, err)
		}
	}
	twoCooks()
	assert.False(t, accepted(), "reopened identically: not accepted")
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

// The note names a rule that stays open in the household's language and with its
// day names, and one that a line of the note explains only there.
func TestService_OpenRulesInAGermanNote(t *testing.T) {
	testhelper.Slow(t, "plans a week that cannot reach its minimum, so every lift of every day is tried; one goroutine, nothing for -race to find")
	e := newSvcEnv(t)
	e.exec(`UPDATE user_profile SET locale = 'de', kcal_target = 4500 WHERE id = 1`)
	e.userPlate(sun, e.lunch, e.mains[5])
	e.userPlate(sun, e.dinner, e.mains[6])
	h2 := planning.Issue{Rule: "H2", Code: planning.CodeTooManyCookOccasions, Date: sun, Params: map[string]any{"count": 2, "max": 1}}
	require.NoError(t, sqlite.NewPlanAcceptRepo(e.db).Put(e.ctx, e.start, planning.Accept(h2)))

	end := e.runs.end(e.generate(e.req()))

	assert.Equal(t, airun.StatusPartial, end.Status, end.Notes)
	assert.Contains(t, end.ViolationsJSON, planning.CodeKcalBelowFloor)
	assert.Contains(t, end.Notes, "Unter dem Tagesminimum (")
	assert.Contains(t, end.Notes, "In diesem Plan noch offen: Kochzeiten pro Tag (So).", "not the day minimum again")
	assert.NotContains(t, end.Notes, "2026-")
}
