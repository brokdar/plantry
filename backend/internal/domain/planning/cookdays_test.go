package planning_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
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
