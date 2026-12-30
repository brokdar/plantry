package planning_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// The week cooks on at most plan.max_cook_days_per_week days. The Mon–Fri
// breakfast is a routine: no cooking time, no cooking day.

func (e *svcEnv) maxCookDays(n string) {
	e.t.Helper()
	require.NoError(e.t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_cook_days_per_week", n))
}

// cookingDays lists the window's days with a batch cooked on them, the routine
// oats apart.
func (e *svcEnv) cookingDays() []string {
	e.t.Helper()
	ss, _, err := e.deps.Sessions.ListInRange(e.ctx, e.start, e.start.AddDate(0, 0, 6))
	require.NoError(e.t, err)
	var out []string
	for _, s := range ss {
		if d := s.CookDate.Format(time.DateOnly); s.FoodID != e.oats && !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// openCookDays are the board's open too_many_cook_days, by date.
func (e *svcEnv) openCookDays() []string {
	e.t.Helper()
	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(e.t, err)
	var out []string
	for _, is := range p.Issues {
		if is.Code == planning.CodeTooManyCookDays {
			out = append(out, is.Date)
		}
	}
	return out
}

func TestService_WeekCookDaysKeepsTheLimit(t *testing.T) {
	e := newSvcEnv(t)
	e.maxCookDays("3")
	end := finished(t, e, e.generate(e.req()))
	assert.LessOrEqual(t, len(e.cookingDays()), 3, "%v", e.cookingDays())
	assert.Empty(t, e.openCookDays())
	assert.NotContains(t, end.ViolationsJSON, planning.CodeTooManyCookDays)
	if end.Status == airun.StatusPartial {
		assert.Contains(t, end.Notes, `"Cooking days per week"`)
	}
}

// Pinned meals cook on four days under a limit of three: the user's own break.
// The run adds no cooking day, saves the week, leaves the break open on the
// latest of them and names it.
func TestService_WeekCookDaysPinnedCooksBeyondTheLimitDoNotStopTheRun(t *testing.T) {
	e := newSvcEnv(t)
	e.maxCookDays("3")
	pinned := []string{sat, mon, tue, fri}
	for i, d := range pinned {
		p := e.userPlate(d, e.dinner, e.mains[i+3])
		_, err := e.plates.Confirm(e.ctx, plate.RowSet{PlateIDs: []int64{p.ID}})
		require.NoError(t, err)
	}
	end := finished(t, e, e.generate(e.req()))
	assert.Equal(t, pinned, e.cookingDays(), "the run cooks on no other day")
	assert.Greater(t, len(e.window()), len(pinned), "the week is planned around them")
	assert.Equal(t, []string{fri}, e.openCookDays(), "the break stays open on the latest cooking day")
	assert.Contains(t, end.Notes, "Cooking days this week: 4, the limit is 3.")
	assert.Contains(t, end.Notes, "Fri dinner: Main 07")
}

// A wish for five cooking days wins over the setting of three in its run.
func TestService_WeekCookDaysAWishWinsOverTheSetting(t *testing.T) {
	run := func(wish int) (cooks, open []string, notes string) {
		e := newSvcEnv(t)
		e.maxCookDays("3")
		e.deps.Extractor = &fakeExtractor{c: planning.Constraints{MaxCookDays: wish}}
		e.deps.Choosers = map[airun.Chooser]planning.Chooser{airun.ChooserHeuristic: planning.Heuristic{}}
		e.svc = planning.NewService(e.deps)
		req := e.req()
		req.Chooser, req.Instruction = airun.ChooserLLM, "up to five cooking days are fine this week"
		end := e.runs.end(e.generate(req))
		require.NotEqual(t, airun.StatusError, end.Status, "%s %s", end.ErrorKey, end.Notes)
		return e.cookingDays(), e.openCookDays(), end.Notes
	}
	five, open, notes := run(5)
	assert.Greater(t, len(five), 3, "the wish lifts the setting's limit")
	assert.LessOrEqual(t, len(five), 5)
	assert.Equal(t, five[3:], slices.Compact(open), "the setting stays: the board marks the days beyond it")
	assert.Contains(t, notes, `because your wish allows up to 5; your setting "Cooking days per week" is 3`)
	none, open, notes := run(0)
	assert.LessOrEqual(t, len(none), 3, "a wish that states no limit leaves the setting")
	assert.Empty(t, open)
	assert.NotContains(t, notes, "your wish allows")
}

// Replanning a day of a week that cooks on all the days it may keeps the
// number of cooking days.
func TestService_WeekCookDaysRegenerateADayAddsNoCookingDay(t *testing.T) {
	testhelper.Slow(t, "plans five weeks and replans a day of each; one goroutine, nothing for -race to find")
	for _, d := range []string{sat, sun, mon, tue, wed} {
		t.Run(day(d).Weekday().String(), func(t *testing.T) {
			e := newDayEnv(t)
			e.maxCookDays("3")
			finished(t, e, e.generate(e.req()))
			before := e.cookingDays()
			end := e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: day(d)}))
			assert.NotEqual(t, airun.StatusError, end.Status, "%s", end.Notes)
			assert.LessOrEqual(t, len(e.cookingDays()), 3, "before %v, after %v", before, e.cookingDays())
			assert.Empty(t, e.openCookDays())
		})
	}
}

// S1 with the week's limit: the orphan batch would open one more cooking day on
// Friday, so it goes, although Friday is free.
func TestReplan_OrphanDoesNotOpenACookingDayBeyondTheWeeksLimit(t *testing.T) {
	e, _, q := orphanEnv(t)
	pv, err := e.svc.PreviewReplan(e.ctx, q)
	require.NoError(t, err)
	require.Len(t, pv.Moved, 1, "without a limit it moves")

	e.maxCookDays("2")
	e.userPlate(sat, e.dinner, e.mains[6])
	e.userPlate(sun, e.dinner, e.mains[2])
	pv, err = e.svc.PreviewReplan(e.ctx, q)
	require.NoError(t, err)
	assert.Empty(t, pv.Moved, "Saturday and Sunday are the two cooking days, also before the replanned range")
	assert.Len(t, pv.Dropped, 1)

	e.maxCookDays("3")
	pv, err = e.svc.PreviewReplan(e.ctx, q)
	require.NoError(t, err)
	assert.Len(t, pv.Moved, 1, "a third cooking day is left")
}
