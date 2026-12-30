package planning_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// One dish for several lunches in a row (time_slots.same_dish_days).

// sameDish asks for the same dish for n lunches in a row; its dishes keep four
// days, the odd ones two.
func (e *svcEnv) sameDish(n int) {
	e.t.Helper()
	e.exec(`UPDATE time_slots SET same_dish_days = ? WHERE id = ?`, n, e.lunch)
	e.exec(`UPDATE foods SET keep_days = 4 WHERE role = 'main'`)
	e.exec(`UPDATE foods SET keep_days = 2 WHERE role = 'main' AND id % 2 = 1`)
}

// lunchBatches are the batches the window's lunches eat, in order, 0 for a cold
// plate.
func (e *svcEnv) lunchBatches() []int64 {
	e.t.Helper()
	var out []int64
	week := e.window()
	for d := range 7 {
		p, ok := week[key(e.start.AddDate(0, 0, d).Format(time.DateOnly), e.lunch)]
		require.True(e.t, ok, "lunch of day %d", d+1)
		id := int64(0)
		if ref := p.Components[0].CookSessionID; ref != nil {
			id = *ref
		}
		out = append(out, id)
	}
	return out
}

// noBreaks requires the board of the env's week to be without violations, but
// for the very first dinner no cooking time is left for, and without S8 hints on
// a main.
func (e *svcEnv) noBreaks(what string) {
	e.t.Helper()
	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(e.t, err)
	for _, is := range p.Issues {
		if is.Code != planning.CodeMissingPlate || is.Date != sat {
			assert.NotEqual(e.t, planning.SeverityViolation, is.Severity, "%s: %s %s", what, is.Code, is.Date)
		}
	}
	for _, is := range p.Soft {
		assert.False(e.t, is.Code == planning.CodeDishRepeats && is.Params["name"] != "Oats", "%s: %v", what, is.Params)
	}
}

func changes(batches []int64) int {
	n := 1
	for i := 1; i < len(batches); i++ {
		if batches[i] != batches[i-1] {
			n++
		}
	}
	return n
}

// Three weeks with dinners cooked for themselves: every week's lunches eat few
// batches, the last batch of a week goes on into the next one, and nothing is
// cooked twice. Replanning any day or any lunch of the second week changes that
// meal (the household asked for another one) and leaves the others of its run on
// their batch.
func TestService_SameDishDaysThroughEveryRun(t *testing.T) {
	testhelper.Slow(t, "plans three weeks and replans one by day and by meal; one goroutine, nothing for -race to find")
	e := newDayEnv(t)
	e.exec(`UPDATE app_settings SET value = '3' WHERE key = 'plan.max_dish_meals_per_week'`)
	e.noBatch(e.dinner)
	e.sameDish(4)
	first := e.start
	var before int64
	for n := range 3 {
		e.start = first.AddDate(0, 0, 7*n)
		end := finished(t, e, e.generate(e.req()))
		batches := e.lunchBatches()
		assert.LessOrEqual(t, changes(batches), 4, "week %d: %v %s", n+1, batches, end.Notes)
		if n > 0 {
			assert.Equal(t, before, batches[0], "week %d goes on with the batch of the week before", n+1)
		}
		before = batches[6]
		e.noBreaks(fmt.Sprintf("week %d", n+1))
	}

	e.start = first.AddDate(0, 0, 7)
	others := func(what string, d int, was, now []int64) {
		for i := range was {
			if i != d {
				assert.Equal(t, was[i], now[i], "%s: lunch of day %d", what, i+1)
			}
		}
	}
	for d := range 7 {
		date := e.start.AddDate(0, 0, d)
		was := e.lunchBatches()
		end := e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: date}))
		require.NotEqual(t, airun.StatusError, end.Status, "%s %s", date.Weekday(), end.Notes)
		others("day "+date.Weekday().String(), d, was, e.lunchBatches())
		e.noBreaks("day " + date.Weekday().String())
	}
	for d := range 7 {
		was := e.lunchBatches()
		p := e.window()[key(e.start.AddDate(0, 0, d).Format(time.DateOnly), e.lunch)]
		end := e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: p.ID}))
		require.NotEqual(t, airun.StatusError, end.Status, "%s", end.Notes)
		others(fmt.Sprintf("lunch %d", d+1), d, was, e.lunchBatches())
		e.noBreaks(fmt.Sprintf("lunch %d", d+1))
	}
}

// sameDishDays asks for the same dish for n lunches in a row (0: does not).
func (e *svcEnv) sameDishDays(n int) {
	e.exec(`UPDATE time_slots SET same_dish_days = ? WHERE id = ?`, n, e.lunch)
}

// hardOf is the hard issues of the board's window per rule code.
func (e *svcEnv) hardOf() map[string]int {
	e.t.Helper()
	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(e.t, err)
	n := map[string]int{}
	for _, is := range p.Issues {
		if is.Severity == planning.SeverityViolation {
			n[is.Code]++
		}
	}
	return n
}

// A week the wish would leave with a broken rule (nothing was saved then) or a
// day under its minimum energy is the week without the wish, and the note says so;
// the dish-a-day limit, which plans twice itself, changes nothing about it. A
// replan of any day or lunch of that week does as well as without the wish.
func TestService_TheWishCostsNoRuleAndNoDay(t *testing.T) {
	testhelper.Slow(t, "compares saved weeks and replans with and without the wish; the other service tests race the run itself")
	rules := func(e *svcEnv) {
		e.exec(`UPDATE foods SET archived = 1 WHERE id IN (?, ?)`, e.mains[8], e.mains[9])
		for i, k := range []int{1, 3, 4, 4, 5, 4, 5, 1} {
			e.exec(`UPDATE foods SET keep_days = ?, freezable = 1 WHERE id = ?`, k, e.mains[i])
		}
		e.exec(`UPDATE user_profile SET meat_days_per_week_max = 2 WHERE id = 1`)
		for k, v := range map[string]string{"plan.freezing_enabled": "true", "plan.max_cook_occasions_per_day": "2", "plan.max_dish_meals_per_week": "3"} {
			e.exec(`UPDATE app_settings SET value = ? WHERE key = ?`, v, k)
		}
	}
	energy := func(e *svcEnv) {
		e.noBatch(e.dinner)
		e.exec(`UPDATE foods SET keep_days = 4 WHERE role = 'main'`)
		e.exec(`UPDATE foods SET cook_minutes = 0 WHERE id = ?`, e.mains[1])
		e.exec(`UPDATE user_profile SET cook_days = 68, kcal_target = 1800, weight_kg = 75 WHERE id = 1`)
	}
	aDay := func(e *svcEnv) {
		for i, k := range []int{2, 4, 4, 1, 1, 2, 1, 2, 4, 5} {
			e.exec(`UPDATE foods SET keep_days = ?, freezable = ?, archived = ? WHERE id = ?`, k, i%2, i == 1 || i == 2 || i == 4, e.mains[i])
		}
		e.exec(`UPDATE foods SET cook_minutes = 0 WHERE id = ?`, e.mains[9])
		e.exec(`UPDATE app_settings SET value = 'true' WHERE key = 'plan.freezing_enabled'`)
		e.exec(`UPDATE user_profile SET meat_days_per_week_max = 2, kcal_target = 1500, weight_kg = 75 WHERE id = 1`)
		require.NoError(e.t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_dish_meals_per_day", "1"))
	}
	for _, c := range []struct {
		name   string
		house  func(*svcEnv)
		days   int
		why    string
		replan []int // days of the week
	}{
		{"rule, 3 days", rules, 3, "a fixed rule would have been broken", []int{0, 1, 2, 3, 4, 5, 6}},
		{"rule, 5 days", rules, 5, "a fixed rule would have been broken", nil},
		{"energy", energy, 4, "more days would have stayed under their minimum energy", []int{4, 6}},
		{"energy, a dish once a day", aDay, 4, "more days would have stayed under their minimum energy", []int{6}},
	} {
		t.Run(c.name, func(t *testing.T) {
			plain, wish := newDayEnv(t), newDayEnv(t)
			c.house(plain)
			c.house(wish)
			wish.sameDishDays(c.days)
			was, now := plain.runs.end(plain.generate(plain.req())), wish.runs.end(wish.generate(wish.req()))
			note := fmt.Sprintf("You asked for the same dish %d days in a row for lunch. This plan is made without it: with it %s.", c.days, c.why)
			assert.Equal(t, was.Status, now.Status, now.Notes)
			assert.Contains(t, now.Notes, note)
			assert.Equal(t, strings.Fields(was.Notes), strings.Fields(strings.Replace(now.Notes, note, "", 1)), "it is the plan without the wish")
			assert.Equal(t, plain.hardOf(), wish.hardOf())
			for _, d := range c.replan {
				for _, kind := range []planning.ScopeKind{planning.ScopeDay, planning.ScopePlate} {
					run := func(e *svcEnv) planning.RunEnd {
						sc := planning.Scope{Kind: kind, Date: e.start.AddDate(0, 0, d)}
						if kind == planning.ScopePlate {
							p, ok := e.window()[key(sc.Date.Format(time.DateOnly), e.lunch)]
							if !ok {
								return planning.RunEnd{}
							}
							sc = planning.Scope{Kind: kind, PlateID: p.ID}
						}
						return e.runs.end(e.regenerate(sc))
					}
					was, now := run(plain), run(wish)
					if was.Status != airun.StatusError {
						assert.NotEqual(t, airun.StatusError, now.Status, "%s %d: %s", kind, d, now.Notes)
					}
				}
			}
		})
	}
}

// A clean week is planned once, one the wish would spoil twice.
func TestService_OnlyASpoiledWeekIsPlannedTwice(t *testing.T) {
	for days, want := range map[int]int{2: 1, 4: 2} {
		e := newLLMEnv(t)
		e.exec(`UPDATE foods SET archived = 1 WHERE id IN (?, ?)`, e.mains[8], e.mains[9])
		for i, k := range []int{1, 3, 4, 4, 5, 4, 5, 1} {
			e.exec(`UPDATE foods SET keep_days = ?, freezable = 1 WHERE id = ?`, k, e.mains[i])
		}
		e.exec(`UPDATE user_profile SET meat_days_per_week_max = 2 WHERE id = 1`)
		for k, v := range map[string]string{"plan.freezing_enabled": "true", "plan.max_cook_occasions_per_day": "2", "plan.max_dish_meals_per_week": "3"} {
			e.exec(`UPDATE app_settings SET value = ? WHERE key = ?`, v, k)
		}
		e.sameDishDays(days)
		req := e.req()
		req.Chooser = airun.ChooserHeuristic
		steps := names(e.toolSteps(e.generate(req)))
		got := 0
		for _, n := range steps {
			if n == planning.HeuristicChoicesStep {
				got++
			}
		}
		assert.Equal(t, want, got, "%d days: %v", days, steps)
	}
}

// Cooking on Sunday and Wednesday only, one time, with fresh dinners: past the two
// days asked for the lunches go on with Sunday's batch, which keeps, before they
// stay empty.
func TestService_PastTheRunBeforeAnEmptyLunch(t *testing.T) {
	e := newDayEnv(t)
	e.noBatch(e.dinner)
	for i, k := range []int{4, 4, 4, 1, 2, 3, 4, 1, 2, 2} {
		e.exec(`UPDATE foods SET keep_days = ?, freezable = ? WHERE id = ?`, k, i%2, e.mains[i])
	}
	e.exec(`UPDATE app_settings SET value = 'true' WHERE key = 'plan.freezing_enabled'`)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	require.NoError(t, testsvc.Settings(e.db).Set(e.ctx, "plan.max_cook_occasions_per_day", "1"))
	e.sameDishDays(2)
	e.generate(e.req())
	week := e.window()
	for d := 1; d < 7; d++ { // Saturday comes before the first cooking day
		assert.Contains(t, week, key(e.start.AddDate(0, 0, d).Format(time.DateOnly), e.lunch))
	}
}

// A run that reaches over the week's end counts the same on the board, after an
// edit and for the planner, in both weeks (S8): the fourth lunch of the run is
// one of the four days, the fifth is not.
func TestService_ARunOverTheWeeksEndCountsAlike(t *testing.T) {
	e := newDayEnv(t)
	e.exec(`UPDATE app_settings SET value = '3' WHERE key = 'plan.max_dish_meals_per_week'`)
	e.sameDish(4)
	dish := e.mains[3]
	e.exec(`UPDATE foods SET keep_days = 7 WHERE id = ?`, dish)
	first := e.start
	batch := *e.userPlate("2026-11-11", e.lunch, dish).Components[0].CookSessionID
	_, err := e.plates.SetSessionPortions(e.ctx, batch, plate.SessionPortions{Portions: 20})
	require.NoError(t, err)
	eat := func(date string, slot int64) {
		one := 1.0
		_, err := e.plates.Create(e.ctx, plate.PlateInput{Date: day(date), SlotID: slot, Components: []plate.PlateComponent{{FoodID: dish, Portions: &one, CookSessionID: &batch}}})
		require.NoError(t, err)
	}
	counted := func(is []planning.Issue) int {
		for _, i := range is {
			if i.Code == planning.CodeDishRepeats {
				return i.Params["meals"].(int)
			}
		}
		return 0
	}
	check := func(what string, start time.Time, want int) {
		t.Helper()
		view := testsvc.PlanView(e.db)
		p, err := view.Plan(e.ctx, &start, day(svcToday))
		require.NoError(t, err)
		assert.Equal(t, want, counted(p.Soft), "%s: board", what)
		edit, err := view.WindowIssues(e.ctx, []time.Time{start}, day(svcToday))
		require.NoError(t, err)
		assert.Equal(t, want, counted(edit[start]), "%s: edit", what)
		w := window.Window{Start: start, End: start.AddDate(0, 0, 6)}
		st, err := e.deps.Builder.Build(e.ctx, w, day(svcToday), w.Start, w.End)
		require.NoError(t, err)
		assert.Equal(t, want, counted(planning.Evaluate(st, planning.WindowTarget(st)).Issues), "%s: planner", what)
	}
	second := first.AddDate(0, 0, 7)
	for _, d := range []string{"2026-11-12", "2026-11-13", "2026-11-14"} {
		eat(d, e.lunch)
	}
	for _, d := range []string{"2026-11-14", "2026-11-15", "2026-11-16"} {
		eat(d, e.dinner)
	}
	check("the first week holds three of the run", first, 0)
	check("the second one the fourth, and three dinners", second, 0)
	eat("2026-11-15", e.lunch)
	check("a fifth lunch counts", second, 4)
}

// A household that cooks ahead for the next week: its lunches before the first
// cooking day are State.Ahead, those a run can still reach behind them AheadRun.
func TestBuild_TheLunchesARunReachesNextWeek(t *testing.T) {
	e := newDayEnv(t)
	e.noBatch(e.dinner)
	days := func(cells []plate.CellKey) []string {
		var out []string
		for _, c := range cells {
			if c.SlotID == e.lunch {
				out = append(out, c.Date.Format(time.DateOnly))
			}
		}
		return out
	}
	w := window.Window{Start: e.start, End: e.start.AddDate(0, 0, 6)}
	for n, want := range map[int][]string{0: nil, 2: {"2026-11-15", "2026-11-16"}, 4: {"2026-11-15", "2026-11-16", "2026-11-17", "2026-11-18"}} {
		e.sameDishDays(n)
		st, err := e.deps.Builder.Build(e.ctx, w, day(svcToday), w.Start, w.End)
		require.NoError(t, err)
		assert.Equal(t, []string{"2026-11-14"}, days(st.Ahead), "%d days", n)
		assert.Equal(t, want, days(st.AheadRun), "%d days", n)
	}
}
