package planning_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// Few cooking days over several weeks, through every kind of run.

// fewDays cooks on the days of the mask only; every second main keeps four days,
// the others two, and a dish may be eaten in three meals a week.
func (e *svcEnv) fewDays(mask int) {
	e.t.Helper()
	e.exec(`UPDATE user_profile SET cook_days = ? WHERE id = 1`, mask)
	e.exec(`UPDATE app_settings SET value = '3' WHERE key = 'plan.max_dish_meals_per_week'`)
	e.exec(`UPDATE foods SET keep_days = 4 WHERE role IN ('main', 'side_veg') AND kind = 'composed'`)
	e.exec(`UPDATE foods SET keep_days = 2 WHERE role = 'main' AND id % 2 = 1`)
	e.exec(`UPDATE foods SET freezable = 1 WHERE role IN ('main', 'side_veg') AND kind = 'composed'`)
}

// emptyMeals are the lunches and dinners of the window without a plate.
func (e *svcEnv) emptyMeals() []string {
	e.t.Helper()
	var out []string
	week := e.window()
	for d := range 7 {
		for _, slot := range []int64{e.lunch, e.dinner} {
			k := key(e.start.AddDate(0, 0, d).Format(time.DateOnly), slot)
			if _, ok := week[k]; !ok {
				out = append(out, k)
			}
		}
	}
	return out
}

// spare is what the mains cooked from first on have cooked for no meal.
func (e *svcEnv) spare(first time.Time) float64 {
	e.t.Helper()
	ss, _, err := e.deps.Sessions.ListInRange(e.ctx, first, first.AddDate(0, 0, 27))
	require.NoError(e.t, err)
	out := 0.0
	for _, s := range ss {
		if s.FoodID == e.oats {
			continue
		}
		v, err := e.plates.Session(e.ctx, s.ID)
		require.NoError(e.t, err)
		out += v.Surplus
	}
	return out
}

// Three weeks that cook on few days. Every meal from the first
// cooking day on is fed, though that takes more meals of a dish than the household
// likes; the board hints at each of those dishes and at no other. Every day and
// every meal of the second week, and the whole of it, can be planned again: no run fails, no meal
// becomes empty, no hard rule breaks and nothing is cooked twice.
func TestService_FewCookingDaysThroughEveryRun(t *testing.T) {
	testhelper.Slow(t, "replans four weeks as a whole, by day and by meal; one goroutine, nothing for -race to find")
	t.Run("Wednesday and Sunday, days", func(t *testing.T) { everyRun(t, 68, false, false) })
	t.Run("Wednesday and Sunday, meals", func(t *testing.T) { everyRun(t, 68, false, true) })
	t.Run("Sunday with a freezer, days", func(t *testing.T) { everyRun(t, 64, true, false) })
	t.Run("Sunday with a freezer, meals", func(t *testing.T) { everyRun(t, 64, true, true) })
}

// everyRun plans the second week again as a whole and then day by day or meal by meal.
func everyRun(t *testing.T, mask int, freeze, meals bool) {
	t.Helper()
	e := newDayEnv(t)
	e.fewDays(mask)
	if freeze {
		e.exec(`UPDATE app_settings SET value = 'true' WHERE key = 'plan.freezing_enabled'`)
	}
	first := e.start
	check := func(what string, end planning.RunEnd) {
		t.Helper()
		require.NotEqual(t, airun.StatusError, end.Status, "%s: %s %s", what, end.ErrorKey, end.Notes)
		assert.Empty(t, e.cooksOffDays(), what)
		if e.start.After(first) {
			assert.Empty(t, e.emptyMeals(), "%s: %s", what, end.Notes)
		}
		p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
		require.NoError(t, err)
		for _, is := range p.Issues {
			assert.True(t, is.Severity != planning.SeverityViolation || is.Code == planning.CodeMissingPlate, "%s: %s %s", what, is.Code, is.Date)
		}
		meals, hints := map[int64]int{}, map[int64]bool{}
		for _, pl := range e.window() {
			for _, c := range pl.Components {
				if c.CookSessionID != nil && c.FoodID != e.oats {
					meals[c.FoodID]++
				}
			}
		}
		for _, is := range p.Soft {
			if id, ok := is.Params["food_id"].(int64); ok && is.Code == planning.CodeDishRepeats {
				hints[id] = true
			}
		}
		for _, id := range e.mains {
			assert.Equal(t, meals[id] > 3, hints[id], "%s: main %d in %d meals", what, id, meals[id])
		}
	}
	for n := range 3 {
		e.start = first.AddDate(0, 0, 7*n)
		check(fmt.Sprintf("week %d", n+1), finished(t, e, e.generate(e.req())))
	}

	e.start = first.AddDate(0, 0, 7)
	spare := e.spare(first)
	third := func(what string) {
		t.Helper()
		assert.LessOrEqual(t, e.spare(first), spare, "%s: portions cooked for no meal", what)
		second := e.start
		e.start = second.AddDate(0, 0, 7)
		assert.Empty(t, e.emptyMeals(), "%s: the third week", what)
		e.start = second
	}
	check("week 2 again", finished(t, e, e.generate(e.req())))
	third("week 2 again")
	for d := range 7 {
		if meals {
			break
		}
		what := fmt.Sprintf("day %d", d+1)
		check(what, e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: e.start.AddDate(0, 0, d)})))
		third(what)
	}
	if !meals {
		// Last week's batch gave the first day's portions up with the meal it was
		// replaced in, so a whole new plan has nothing left for that day and says so.
		end := finished(t, e, e.generate(e.req()))
		assert.Contains(t, end.Notes, "nothing cooked last week is left for them")
		return
	}
	for d := range 7 {
		for _, slot := range []int64{e.lunch, e.dinner} {
			what := fmt.Sprintf("day %d slot %d", d+1, slot)
			p, ok := e.window()[key(e.start.AddDate(0, 0, d).Format(time.DateOnly), slot)]
			require.True(t, ok, what)
			check(what, e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: p.ID})))
			third(what)
		}
	}
}
