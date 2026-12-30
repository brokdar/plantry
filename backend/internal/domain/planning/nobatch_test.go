package planning_test

import (
	"fmt"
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

// Slots that take no batch of a lunch or dinner dish (time_slots.takes_batch).

func (e *svcEnv) noBatch(slots ...int64) {
	e.t.Helper()
	for _, id := range slots {
		e.exec(`UPDATE time_slots SET takes_batch = 0 WHERE id = ?`, id)
	}
}

// openNoBatch are the board's open no_batch_meal, as "date/slot".
func (e *svcEnv) openNoBatch() []string {
	e.t.Helper()
	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(e.t, err)
	var out []string
	for _, is := range p.Issues {
		if is.Code == planning.CodeNoBatchMeal {
			require.NotNil(e.t, is.SlotID)
			out = append(out, key(is.Date, *is.SlotID))
		}
	}
	return out
}

// The dinners are cooked for themselves, one cooking a day. Saturday's first
// meals have no batch before them and take the day's one cooking time, so its
// dinner is empty (named) until its day is replanned; from Sunday on the other
// meals eat batches. Replanning any day or any dinner keeps every dinner fresh.
func TestService_NoBatchDinnersStayFreshThroughEveryRun(t *testing.T) {
	testhelper.Slow(t, "plans a week and replans it by day and by meal; one goroutine, nothing for -race to find")
	e := newDayEnv(t)
	e.noBatch(e.dinner)
	end := finished(t, e, e.generate(e.req()))
	check := func(what string) {
		t.Helper()
		assert.Empty(t, e.openNoBatch(), what)
		week := e.window()
		for d := range 7 {
			date := e.start.AddDate(0, 0, d).Format(time.DateOnly)
			p, planned := week[key(date, e.dinner)]
			if !planned {
				assert.Equal(t, sat, date, "%s: only the first dinner is empty", what)
			}
			for _, c := range p.Components {
				if c.CookSessionID == nil || !slices.Contains(e.mains, c.FoodID) {
					continue
				}
				ss, err := e.plates.Session(e.ctx, *c.CookSessionID)
				require.NoError(t, err)
				assert.Equal(t, key(date, e.dinner), key(ss.CookDate.Format(time.DateOnly), ss.CookSlotID), "%s: the dinner is cooked for itself", what)
			}
		}
	}
	assert.Contains(t, end.Notes, `Sat dinner stays empty: "Takes leftovers" is off for dinner,`)
	assert.Contains(t, end.Notes, `"Cooking sessions per day" is 1.`)
	check("generate")
	for d := range 7 {
		date := e.start.AddDate(0, 0, d)
		end = e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: date}))
		assert.NotEqual(t, airun.StatusError, end.Status, "%s %s", date.Weekday(), end.Notes)
		check("day " + date.Weekday().String())
	}
	for d := range 7 {
		p, ok := e.window()[key(e.start.AddDate(0, 0, d).Format(time.DateOnly), e.dinner)]
		if !ok {
			continue
		}
		end = e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: p.ID}))
		assert.NotEqual(t, airun.StatusError, end.Status, "%s", end.Notes)
		check(fmt.Sprintf("dinner %d", d))
	}
}

// Leftovers the user pinned on a dinner that takes no batch are their own
// break: the run saves the week, leaves it open and names it.
func TestService_NoBatchPinnedLeftoversDoNotStopTheRun(t *testing.T) {
	for _, locale := range []string{"en", "de"} {
		t.Run(locale, func(t *testing.T) {
			e := newSvcEnv(t)
			e.exec(`UPDATE user_profile SET locale = ? WHERE id = 1`, locale)
			e.noBatch(e.dinner)
			batch := e.cookedYesterday(e.mains[4])
			one := 1.0
			p, err := e.plates.Create(e.ctx, plate.PlateInput{Date: day(sun), SlotID: e.dinner, Components: []plate.PlateComponent{{FoodID: e.mains[4], Portions: &one, CookSessionID: &batch}}})
			require.NoError(t, err)
			_, err = e.plates.Confirm(e.ctx, plate.RowSet{PlateIDs: []int64{p.ID}})
			require.NoError(t, err)
			require.Equal(t, []string{key(sun, e.dinner)}, e.openNoBatch())

			end := finished(t, e, e.generate(e.req()))
			assert.Equal(t, []string{key(sun, e.dinner)}, e.openNoBatch(), "only the pinned one, still open")
			want := `Sun dinner has leftovers of Main 05, although "Takes leftovers" is off for this meal.`
			if locale == "de" {
				want = "So Abendessen: Hier stehen Reste von Main 05, obwohl „Reste erlaubt“ für diese Mahlzeit aus ist."
			}
			assert.Contains(t, end.Notes, want)
			assert.Greater(t, len(e.window()), 15, "the week is planned around it")
		})
	}
}

// A pinned meal eats a batch after it stopped keeping, and the dish cannot be
// frozen: the break is the user's own, so the run saves the week, leaves it open
// and names it. The same batch of a dish that can be frozen is no break.
func TestService_APinnedMealPastItsKeepDaysDoesNotStopTheRun(t *testing.T) {
	for _, c := range []struct {
		locale    string
		freezable bool
		want      string
	}{
		{"en", false, "Thu dinner: Main 05 no longer keeps by then."},
		{"de", false, "Do Abendessen: Main 05 ist bis dahin nicht mehr haltbar."},
		{"en", true, ""},
	} {
		t.Run(fmt.Sprintf("%s freezable=%t", c.locale, c.freezable), func(t *testing.T) {
			e := newSvcEnv(t)
			e.exec(`UPDATE user_profile SET locale = ? WHERE id = 1`, c.locale)
			e.exec(`UPDATE app_settings SET value = 'true' WHERE key = 'plan.freezing_enabled'`)
			e.exec(`UPDATE foods SET freezable = ? WHERE id = ?`, c.freezable, e.mains[4])
			batch := e.cookedYesterday(e.mains[4])
			one := 1.0
			p, err := e.plates.Create(e.ctx, plate.PlateInput{Date: day(thu), SlotID: e.dinner, Components: []plate.PlateComponent{{FoodID: e.mains[4], Portions: &one, CookSessionID: &batch}}})
			require.NoError(t, err)
			_, err = e.plates.Confirm(e.ctx, plate.RowSet{PlateIDs: []int64{p.ID}})
			require.NoError(t, err)
			if c.freezable {
				_, err = e.plates.SetSessionPortions(e.ctx, batch, plate.SessionPortions{Portions: 4, FrozenPortions: 1})
				require.NoError(t, err)
			}
			late := func() []string {
				b, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
				require.NoError(t, err)
				out := []string{}
				for _, v := range b.Sessions {
					for _, w := range v.Warnings {
						for k, p := range e.window() {
							if w.Code == plate.WarnPastKeepDays && p.ID == *w.PlateID {
								out = append(out, k)
							}
						}
					}
				}
				return out
			}
			want := []string{}
			if !c.freezable {
				want = append(want, key(thu, e.dinner))
			}
			require.Equal(t, want, late(), "the board shows the break")

			end := finished(t, e, e.generate(e.req()))
			assert.Equal(t, want, late(), "only the pinned one, still open")
			assert.Contains(t, end.Notes, c.want)
			assert.Equal(t, p.ID, e.window()[key(thu, e.dinner)].ID, "the pinned meal stays")
			assert.Greater(t, len(e.window()), 15, "the week is planned around it")
		})
	}
}

// The rest of last week's batch feeds the lunches, never a dinner.
func TestService_NoBatchDinnerLeavesLastWeeksBatchToTheLunches(t *testing.T) {
	e := newSvcEnv(t)
	e.noBatch(e.dinner)
	batch := e.cookedYesterday(e.mains[4])
	finished(t, e, e.generate(e.req()))
	meals := e.mealsOf(batch)
	assert.NotEmpty(t, meals)
	for _, m := range meals {
		assert.NotContains(t, m, "/"+fmt.Sprint(e.dinner))
	}
	assert.Empty(t, e.openNoBatch())
}

// A household that cooks on Wednesday and Sunday but wants fresh dinners: the
// dinners between stay empty, and the note names the setting, not a batch.
func TestService_NoBatchDinnersOnDaysWithoutCookingAreNamed(t *testing.T) {
	e := newSvcEnv(t)
	e.noBatch(e.dinner)
	e.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
	end := finished(t, e, e.generate(e.req()))
	assert.Equal(t, airun.StatusPartial, end.Status)
	assert.Contains(t, end.Notes, `stay empty: "Takes leftovers" is off for dinner, so only a dish cooked on the day for that meal or one made without heat can fill it, and none was possible. You cook on Wed and Sun only.`)
	assert.Empty(t, e.openNoBatch())
}

// One cooking a day and dinners cooked for themselves: the dinner takes the
// day's cooking time, so the first lunch of a week eats a batch of the week
// before (breakfast is a full meal here). Its last dinner cooks for them, the note names the batch as it is
// saved, and only the very first week has a dinner nothing could cook.
func TestService_NoBatchDinnersCookTheNextWeeksFirstLunch(t *testing.T) {
	e := newDayEnv(t)
	e.noBatch(e.dinner)
	first := e.start
	for n := range 4 {
		e.start = first.AddDate(0, 0, 7*n)
		end := finished(t, e, e.generate(e.req()))
		week := e.window()
		assert.Empty(t, e.openNoBatch())
		day1 := e.start.Format(time.DateOnly)
		_, planned := week[key(day1, e.dinner)]
		assert.Equal(t, n > 0, planned, "week %d: the first dinner", n+1)
		assert.Len(t, week, map[bool]int{true: 21, false: 20}[n > 0], "week %d", n+1)
		if n > 0 {
			ss, err := e.plates.Session(e.ctx, *week[key(day1, e.lunch)].Components[0].CookSessionID)
			require.NoError(t, err)
			assert.True(t, ss.CookDate.Before(e.start), "week %d: the first lunch eats last week's batch", n+1)
		}
		last := week[key(e.start.AddDate(0, 0, 6).Format(time.DateOnly), e.dinner)]
		name := fmt.Sprintf("Main %02d", slices.Index(e.mains, last.Components[0].FoodID)+1)
		assert.Contains(t, end.Notes, name+" cooked on Fri dinner is enough for next week's Sat breakfast and Sat lunch too: next week's plan eats it first.")
	}

	// Replanning the day that cooks for the next week leaves that week alone:
	// its first day would else cook twice.
	e.start = first
	finished(t, e, e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: first.AddDate(0, 0, 6)}))
	next := first.AddDate(0, 0, 7)
	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &next, day(svcToday))
	require.NoError(t, err)
	for _, is := range p.Issues {
		assert.NotEqual(t, planning.SeverityViolation, is.Severity, "%s %s", is.Code, is.Date)
	}
}
