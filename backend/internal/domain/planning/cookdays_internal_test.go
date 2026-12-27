package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// The pw week starts on Saturday 2026-12-19. Cooking on Sunday and Wednesday
// only (days 6 and 2) leaves Saturday before the first cooking day: there only
// dishes made without heat fit.

var pwSunWed = profile.CookDaysOf([]int{2, 6})

// pwOffDayCooks counts the saved plan's cooking times on days the household
// does not cook on.
func pwOffDayCooks(in ChooseInput, prop Proposal) int {
	x := newIndex(Merge(in.State, in.Target, prop), in.Target)
	n := 0
	for _, d := range in.State.Window.Days() {
		if !in.State.Profile.CookDays.Cooks(d.Weekday()) {
			n += len(x.occasions[dayOf(d)])
		}
	}
	return n
}

func TestHeuristic_CookDaysEveryDayPlansAsBefore(t *testing.T) {
	in := pwCold(pwWithSnack(pwInput(pwLibrary)), true)
	before, _ := pwPlan(t, in)
	in.State.Profile.CookDays = profile.EveryDay
	after, _ := pwPlan(t, in)
	assert.Equal(t, before, after, "all seven days plan byte for byte as no setting")
}

func TestHeuristic_CookDaysFeedTheOtherDaysFromBatches(t *testing.T) {
	tests := []struct {
		name        string
		batch, bowl bool
		note        string
	}{
		{"batch cooking and a cold main", true, true, ""},
		{"batch cooking", true, false, "You cook on Wed and Sun only: Sat lunch"},
		{"no batch cooking and a cold main", false, true, ""},
		{"no batch cooking", false, false, "Batch cooking is off"},
	}
	for _, tc := range tests {
		batch := tc.batch
		t.Run(tc.name, func(t *testing.T) {
			in := pwCold(pwInput(pwLibrary), tc.bowl)
			in.State.Profile.CookDays = pwSunWed
			in.State.Settings.BatchCooking = batch
			in.State.coldCounts = true
			prop, ev := pwPlan(t, in)
			assert.Zero(t, pwOffDayCooks(in, prop), "no cooking on a day without cooking")
			for _, is := range violations(ev.Issues) {
				assert.Equal(t, CodeMissingPlate, is.Code, "no rule breaks but the empty meals: %s %s", is.Code, is.Date)
			}

			merged := Merge(in.State, in.Target, prop)
			offEmpty := 0
			for _, c := range emptyMeals(merged, in.Target) {
				if !pwSunWed.Cooks(c.Date.Weekday()) {
					offEmpty++
				}
			}
			lines := cookDayLines(merged, in.Target, "en")
			if tc.note == "" {
				assert.Zero(t, offEmpty, "a cold main feeds the days without cooking")
				assert.Empty(t, lines)
				return
			}
			require.Positive(t, offEmpty)
			require.Len(t, lines, 1, "an empty meal on a day without cooking has its note")
			assert.Contains(t, lines[0], tc.note)
			t.Logf("%d empty meals on days without cooking: %s", offEmpty, lines[0])
		})
	}
}

// With batch cooking the days without cooking eat the batches of the cooking
// days: more meals are planned than without it.
func TestHeuristic_CookDaysBatchesCoverTheGap(t *testing.T) {
	plan := func(batch bool) int {
		in := pwCold(pwInput(pwLibrary), false)
		in.State.Profile.CookDays = pwSunWed
		in.State.Settings.BatchCooking = batch
		in.State.coldCounts = true
		prop, _ := pwPlan(t, in)
		require.Zero(t, pwOffDayCooks(in, prop))
		n := 0
		for _, c := range pwEmpty(in, prop) {
			n += c
		}
		return n
	}
	assert.Less(t, plan(true), plan(false), "batches feed the days without cooking")
}

func TestCheck_NoCookingDay(t *testing.T) {
	one := 1.0
	in := pwCold(pwInput(pwLibrary), false)
	in.State.Profile.CookDays = pwSunWed
	mon, sun := pwCell(2, pwDinner), pwCell(1, pwDinner)
	fresh := func(id int64, c Cell) Plate {
		return Plate{ID: id, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}}
	}
	tests := []struct {
		name  string
		edit  func(s *State)
		codes int
	}{
		{"a fresh main on Monday", func(s *State) {
			s.Plates = append(s.Plates, fresh(1, Cell{Date: mon.Date, SlotID: mon.SlotID}))
		}, 1},
		{"a fresh main on Sunday", func(s *State) {
			s.Plates = append(s.Plates, fresh(1, Cell{Date: sun.Date, SlotID: sun.SlotID}))
		}, 0},
		{"muesli on Monday", func(s *State) {
			s.Plates = append(s.Plates, Plate{ID: 1, Date: mon.Date, SlotID: pwBreakfast, Eaters: 1, Components: []Component{{FoodID: pwMuesli, Portions: &one}}})
		}, 0},
		{"a routine main on Monday", func(s *State) {
			s.Plates = append(s.Plates, fresh(1, Cell{Date: mon.Date, SlotID: mon.SlotID}))
			for i, c := range s.Cells {
				if c.Key().Equal(mon) {
					s.Cells[i].Mode = availability.ModeRoutine
				}
			}
		}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := in.State
			s.Cells = append([]Cell(nil), in.State.Cells...)
			s.Plates = nil
			tc.edit(&s)
			var got []Issue
			for _, is := range Check(s, Target{Cells: []plate.CellKey{mon, sun, pwCell(2, pwBreakfast)}}) {
				if is.Code == CodeNoCookingDay {
					got = append(got, is)
				}
			}
			require.Len(t, got, tc.codes, "%v", got)
			if tc.codes == 1 {
				assert.Equal(t, "H2", got[0].Rule)
				assert.Equal(t, SeverityViolation, got[0].Severity)
				assert.Equal(t, int64(6), got[0].Params["food_id"], "the issue names the meal that cooks")
				require.NotNil(t, got[0].PlateID)
				assert.Equal(t, int64(1), *got[0].PlateID)
			}
		})
	}
}
