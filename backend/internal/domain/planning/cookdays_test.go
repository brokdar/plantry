package planning_test

import (
	"errors"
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

// The batch cooker cooks on Sunday and Wednesday only (cook_days 68 = bits 2
// and 6). The Mon–Fri breakfast is a routine: no cooking time, no break.

func cooksOn(d time.Time) bool { return d.Weekday() == time.Sunday || d.Weekday() == time.Wednesday }

// cooksOffDays lists the window's batches cooked on a day the household does
// not cook on.
func (e *svcEnv) cooksOffDays() []string {
	e.t.Helper()
	ss, _, err := e.deps.Sessions.ListInRange(e.ctx, e.start, e.start.AddDate(0, 0, 6))
	require.NoError(e.t, err)
	var out []string
	routine := map[int64]bool{e.oats: true}
	for _, s := range ss {
		if !cooksOn(s.CookDate) && !routine[s.FoodID] {
			out = append(out, key(s.CookDate.Format(time.DateOnly), s.CookSlotID))
		}
	}
	return out
}

func TestService_CookDaysGenerationCooksOnlyOnCookingDays(t *testing.T) {
	e := newSvcEnv(t)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	id := e.generate(e.req())
	end := finished(t, e, id)
	assert.Empty(t, e.cooksOffDays(), "no batch cooks on a day without cooking")

	empty := 0
	for _, d := range []string{sat, mon, tue, fri} {
		for _, slot := range []int64{e.lunch, e.dinner} {
			p, ok := e.window()[key(d, slot)]
			if !ok {
				empty++
				continue
			}
			for _, c := range p.Components {
				require.NotNil(t, c.CookSessionID, "%s eats a batch", key(d, slot))
				v, err := e.plates.Session(e.ctx, *c.CookSessionID)
				require.NoError(t, err)
				assert.True(t, cooksOn(v.CookDate), "%s eats a batch of %s", key(d, slot), v.CookDate.Weekday())
			}
		}
	}
	if empty > 0 {
		assert.Contains(t, end.Notes, "You cook on Wed and Sun only", "an empty meal on a day without cooking has a note: %s", end.Notes)
	}
	assert.NotContains(t, end.ViolationsJSON, planning.CodeNoCookingDay)
}

// The week's last cooking day (Wednesday) cooks for the next Saturday, which
// comes before the next week's first cooking day: the batch keeps the
// portions, and the next week's generation eats them first. The first week
// has no batch of the week before: its Saturday has the note that says so.
func TestService_CookDaysAWeekCooksForTheNextWeeksDaysBeforeItsFirstCookingDay(t *testing.T) {
	e := newSvcEnv(t)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	first := finished(t, e, e.generate(e.req()))
	assert.Contains(t, first.Notes, "These days come before this week's first cooking day, and nothing cooked last week is left for them.")
	assert.Contains(t, first.Notes, "cooked on Wed lunch is enough for next week's Sat breakfast, Sat lunch and Sat dinner too")

	week := e.start
	e.start = e.start.AddDate(0, 0, 7)
	req := e.req()
	finished(t, e, e.generate(req))
	assert.Empty(t, e.cooksOffDays(), "the next week cooks only on cooking days too")
	sat := e.start.Format(time.DateOnly)
	for _, slot := range []int64{e.lunch, e.dinner} {
		p, ok := e.window()[key(sat, slot)]
		require.True(t, ok, "%s is planned", key(sat, slot))
		require.NotEmpty(t, p.Components)
		require.NotNil(t, p.Components[0].CookSessionID, "%s eats a batch", key(sat, slot))
		v, err := e.plates.Session(e.ctx, *p.Components[0].CookSessionID)
		require.NoError(t, err)
		assert.True(t, v.CookDate.Before(e.start) && !v.CookDate.Before(week), "%s eats the batch of the week before, cooked %s", key(sat, slot), v.CookDate.Format(time.DateOnly))
	}
}

// A next week that already holds a plate is planned: the week does not cook
// for its days before the first cooking day, even when they are empty.
func TestService_CookDaysAWeekDoesNotCookForAPlannedNextWeek(t *testing.T) {
	e := newSvcEnv(t)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	e.userPlate(e.start.AddDate(0, 0, 11).Format(time.DateOnly), e.dinner, e.mains[0]) // next Wednesday
	first := finished(t, e, e.generate(e.req()))
	assert.NotContains(t, first.Notes, "is enough for next week's")
}

// The household cooks on every day but Monday (cook_days 126). The model is
// told so in the H2 rule; a plan that cooks on Monday is sent back with the
// rule named, and the fixed plan (Monday eats Sunday's batch) is saved.
func TestLLMChooser_RepairsACookOnADayWithoutCooking(t *testing.T) {
	e := newLLMEnv(t)
	e.exec(`UPDATE user_profile SET cook_days = 126 WHERE id = 1`)
	fixed := e.validPlan()
	fixed.Notes = "Monday eats Sunday's leftovers."
	fixed.Sessions[1]["portions"] = 5
	fixed.Sessions = slices.Delete(fixed.Sessions, 2, 3)
	for _, pl := range fixed.Plates {
		if pl["date"] == mon {
			pl["components"] = []map[string]any{{"food_id": e.mains[4], "portions": 1, "session_key": "s1"}}
		}
	}

	id := e.gen(submit(t, "tu_1", e.validPlan()), submit(t, "tu_2", fixed))

	r := e.run(id)
	assert.Equal(t, "ok", r.Status, "violations %s", r.Violations)
	assert.JSONEq(t, `[]`, r.Violations)
	assert.Equal(t, 1, r.RepairAttempts)
	assert.Equal(t, "Monday eats Sunday's leftovers.", r.Notes)
	reqs := e.client.Requests()
	require.Len(t, reqs, 2)
	assert.Contains(t, reqs[0].System, "H2 cook only on Tuesday, Wednesday, Thursday, Friday, Saturday and Sunday (no_cooking_day)")
	feedback := toolResult(t, reqs[1])
	assert.Contains(t, feedback, "1. H2: Monday "+mon+" lunch (slot_id")
	assert.Contains(t, feedback, "is on a day the household does not cook (it cooks on Tuesday, Wednesday, Thursday, Friday, Saturday and Sunday only)")
	var monday int
	require.NoError(t, e.db.QueryRow(`SELECT COUNT(*) FROM cook_sessions WHERE cook_date = ? AND food_id != ?`, mon, e.oats).Scan(&monday))
	assert.Zero(t, monday, "the saved plan cooks nothing on Monday")
}

// pinnedColdMonday is the household that cooks on every day but Monday, with
// a pinned Monday dinner made without heat (no cooking time, no break), and
// validPlan without Monday's cooking: Monday lunch eats Sunday's batch and
// Monday dinner is the pinned plate's. The heuristic fails, so PL1b cannot
// replace the model's plan and the run gate decides on it.
func pinnedColdMonday(t *testing.T) (*llmEnv, *plate.Plate, *jsonPlan) {
	t.Helper()
	e := newLLMEnv(t)
	e.deps.Choosers[airun.ChooserHeuristic] = failingChooser{err: errors.New("no heuristic plan")}
	e.exec(`UPDATE user_profile SET cook_days = 126 WHERE id = 1`)
	e.exec(`UPDATE foods SET prep_minutes = 10, cook_minutes = 0 WHERE id = ?`, e.mains[0])
	pinned := e.userPlate(mon, e.dinner, e.mains[0])
	_, err := e.plates.Confirm(e.ctx, plate.RowSet{PlateIDs: []int64{pinned.ID}})
	require.NoError(t, err)
	p := e.validPlan()
	p.Sessions[1]["portions"] = 4
	p.Sessions = slices.Delete(p.Sessions, 2, 3)
	p.Plates = slices.DeleteFunc(p.Plates, func(pl map[string]any) bool { return pl["date"] == mon && pl["slot_id"] == e.dinner })
	for _, pl := range p.Plates {
		if pl["date"] == mon {
			pl["components"] = []map[string]any{{"food_id": e.mains[4], "portions": 1, "session_key": "s1"}}
		}
	}
	return e, pinned, p
}

// cooksOnMonday counts the saved batches cooked on Monday other than the
// routine oats and the pinned plate's.
func (e *llmEnv) cooksOnMonday(pinned *plate.Plate) int {
	e.t.Helper()
	var n int
	require.NoError(e.t, e.db.QueryRow(`SELECT COUNT(*) FROM cook_sessions WHERE cook_date = ? AND food_id NOT IN (?, ?)`, mon, e.oats, pinned.Components[0].FoodID).Scan(&n))
	return n
}

// The model cooks a batch at Monday dinner, which holds the pinned plate and
// eats none of it (Tuesday dinner does): the no_cooking_day sits on the
// proposed batch, with no row id. It is the run's own break, not the user's:
// the run stops and saves nothing.
func TestLLMChooser_ABatchTheRunCooksOnADayWithoutCookingStopsTheRun(t *testing.T) {
	e, pinned, p := pinnedColdMonday(t)
	p.session("m", e.mains[5], mon, e.dinner, 1)
	p.Sessions[2]["portions"] = 1 // Tuesday's batch feeds Tuesday lunch only
	for _, pl := range p.Plates {
		if pl["date"] == tue && pl["slot_id"] == e.dinner {
			pl["components"] = []map[string]any{{"food_id": e.mains[5], "portions": 1, "session_key": "m"}}
		}
	}

	id := e.gen(submit(t, "tu_1", p), submit(t, "tu_2", p), submit(t, "tu_3", p))

	r := e.run(id)
	assert.Equal(t, "error", r.Status, "notes %s", r.Notes)
	assert.Equal(t, "error.plan.hard_rule_open", r.ErrorKey)
	assert.Contains(t, r.Notes, "nothing was saved: no cooking that day")
	assert.Zero(t, e.cooksOnMonday(pinned), "nothing new cooks on Monday")
}

// The model adds a cooked side to the pinned Monday dinner (plate_id): the
// no_cooking_day sits on that plate, which has an id, but the cooking is the
// run's. The run stops and saves nothing.
func TestLLMChooser_ASideTheRunAddsToAPinnedMealOnADayWithoutCookingStopsTheRun(t *testing.T) {
	e, pinned, p := pinnedColdMonday(t)
	p.Plates = append(p.Plates, map[string]any{
		"plate_id": pinned.ID, "date": mon, "slot_id": e.dinner, "reason": "A side for the pinned dinner",
		"components": []map[string]any{{"food_id": e.sides[0], "portions": 1}},
	})

	id := e.gen(submit(t, "tu_1", p), submit(t, "tu_2", p), submit(t, "tu_3", p))

	r := e.run(id)
	assert.Equal(t, "error", r.Status, "notes %s", r.Notes)
	assert.Equal(t, "error.plan.hard_rule_open", r.ErrorKey)
	got, err := e.plates.Get(e.ctx, pinned.ID)
	require.NoError(t, err)
	assert.Len(t, got.Components, 1, "the pinned dinner gets no side")
	assert.Zero(t, e.cooksOnMonday(pinned))
}

func TestService_CookDaysRegenerateADayWithoutCookingCooksNothingThere(t *testing.T) {
	e := newDayEnv(t)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	finished(t, e, e.generate(e.req()))
	id := e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: day(tue)})
	finished(t, e, id)
	assert.Empty(t, e.cooksOffDays(), "the regenerated Tuesday cooks nothing")
}

// A meal the user pinned that cooks on Tuesday is the user's break: the
// generation still saves the week and leaves the break open on that meal.
func TestService_CookDaysAPinnedCookStaysOpenAndTheRunSaves(t *testing.T) {
	e := newSvcEnv(t)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	pinned := e.userPlate(tue, e.dinner, e.mains[5])
	_, err := e.plates.Confirm(e.ctx, plate.RowSet{PlateIDs: []int64{pinned.ID}})
	require.NoError(t, err)

	id := e.generate(e.req())
	finished(t, e, id)
	w := e.window()
	assert.Equal(t, pinned.ID, w[key(tue, e.dinner)].ID, "the pinned meal stays")
	assert.Greater(t, len(w), 1, "the week is planned around it")
	assert.Equal(t, []string{key(tue, e.dinner)}, e.cooksOffDays(), "the only cook on a day without cooking is the pinned one")
}

// A pinned meal that cooks on Tuesday and holds a listed allergen breaks both
// rules: both are the user's, both stay open on that meal, the notes name
// both, and the run saves the week.
func TestService_CookDaysAPinnedCookWithAnAllergenKeepsBothBreaksAndTheRunSaves(t *testing.T) {
	e := allergenEnv(t, `["peanuts"]`)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	pinned := e.userPlate(tue, e.dinner, e.mains[3]) // holds peanut butter
	_, err := e.plates.Confirm(e.ctx, plate.RowSet{PlateIDs: []int64{pinned.ID}})
	require.NoError(t, err)

	end := e.runs.end(e.generate(e.req()))
	require.NotEqual(t, airun.StatusError, end.Status, "%s %s", end.ErrorKey, end.Notes)
	assert.Contains(t, end.Notes, "is cooked on a day you do not cook on")
	assert.Contains(t, end.Notes, "which your allergies list (peanuts)")
	assert.Equal(t, pinned.ID, e.window()[key(tue, e.dinner)].ID, "the pinned meal stays")

	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(t, err)
	var open []string
	for _, is := range p.Issues {
		if is.Severity == planning.SeverityViolation && is.Code != planning.CodeMissingPlate { // empty meals on days without cooking
			assert.Equal(t, tue, is.Date, "%s %s", is.Code, is.Date)
			assert.Equal(t, e.dinner, *is.SlotID)
			open = append(open, is.Code)
		}
	}
	assert.ElementsMatch(t, []string{planning.CodeNoCookingDay, planning.CodeAllergen}, open)
}

// A household that cooks on Sundays and freezes. The Sunday that cooked for the
// next week can be planned again: its batch stays cooked on the Sunday, also for
// the meals that eat it frozen. So can each day of that week whose lunch eats a
// frozen portion: the batch gives the portion up with the meal, although it still
// counts it as frozen.
func TestService_ADayWithAFrozenPortionIsReplanned(t *testing.T) {
	testhelper.Slow(t, "plans two weeks and replans eight days; one goroutine, nothing for -race to find")
	e := newDayEnv(t)
	for k, v := range map[string]string{"plan.freezing_enabled": "true", "plan.max_dish_meals_per_week": "14"} {
		e.exec(`INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, k, v)
	}
	e.exec(`UPDATE foods SET freezable = 1 WHERE role = 'main'`)
	e.exec(`UPDATE user_profile SET cook_days = 64 WHERE id = 1`)
	first, second := e.start, e.start.AddDate(0, 0, 7)
	finished(t, e, e.generate(e.req()))
	e.start = second
	finished(t, e, e.generate(e.req()))

	e.start = first
	finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: e.start.AddDate(0, 0, 1)}))
	assert.Empty(t, e.cooksOffDays())
	e.start = second
	for d := range 7 {
		end := e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: e.start.AddDate(0, 0, d)}))
		assert.NotEqual(t, "error.plan.hard_rule_open", end.ErrorKey, "day %d: %s", d+1, end.Notes)
	}
}
