package planning

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

const pwSnack = int64(4)

// pwWithSnack adds a snack (a light slot between lunch and dinner) to the week.
func pwWithSnack(in ChooseInput) ChooseInput {
	s := in.State
	s.SlotOrder = plate.SlotOrder{pwBreakfast: 0, pwLunch: 1, pwSnack: 2, pwDinner: 3}
	s.SlotNames[pwSnack] = "slot.snack"
	s.SlotKind[pwSnack] = slot.KindLight
	s.SlotBand[pwSnack] = slot.Band{SlotID: pwSnack, MinPct: 5, MaxPct: 10}
	bands := []slot.Band{s.SlotBand[pwBreakfast], s.SlotBand[pwLunch], s.SlotBand[pwSnack], s.SlotBand[pwDinner]}
	s.SlotShare = slot.Shares(bands)
	for _, d := range s.Window.Days() {
		s.Cells = append(s.Cells, Cell{Date: d, SlotID: pwSnack, Mode: availability.ModePlan})
		in.Target.Cells = append(in.Target.Cells, plate.CellKey{Date: d, SlotID: pwSnack})
	}
	in.State = s
	return in
}

// pwEmpty counts the target's cells without a plate, per slot.
func pwEmpty(in ChooseInput, prop Proposal) map[int64]int {
	out := map[int64]int{}
	for _, c := range emptyMeals(Merge(in.State, in.Target, prop), in.Target) {
		out[c.SlotID]++
	}
	return out
}

// pwCooks is the most cooking times any day of the proposal has.
func pwCooks(prop Proposal) int {
	days := map[int]map[int64]bool{}
	most := 0
	for _, ss := range prop.Sessions {
		d := dayOf(ss.CookDate)
		if days[d] == nil {
			days[d] = map[int64]bool{}
		}
		days[d][ss.CookSlotID] = true
		most = max(most, len(days[d]))
	}
	return most
}

// A breakfast recipe that fits the kitchen's minutes where no main does must
// not take the first day's only cooking time: its lunch and dinner stayed
// empty (the breakfast batch feeds neither).
func TestHeuristic_BreakfastRecipeLeavesTheCookingTimeToLunchAndDinner(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Profile.MinutesWeekday, in.State.Profile.MinutesWeekend = 30, 30
	for id, f := range in.State.Foods {
		f.Minutes = 45
		if id == pwOats {
			f.Minutes = 15
		}
		in.State.Foods[id] = f
	}
	prop, _ := pwPlan(t, in)
	assert.Empty(t, pwEmpty(in, prop), "no meal stays empty")
	assert.Empty(t, violations(Check(Merge(in.State, in.Target, prop), in.Target)))
}

// Without leftovers every meal is cooked on its own, so the day's cooking
// times go to lunch and dinner first; a breakfast or snack cooks only with one
// left over. Before, the day was filled in meal order and the breakfast (then
// the snack) took the cooking times, so lunches and dinners stayed empty.
func TestHeuristic_WithoutLeftoversLunchAndDinnerCookFirst(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		limit int
		snack bool
		empty map[int64]int
		note  string
	}{
		{"one cooking time", 1, false, map[int64]int{pwBreakfast: 7, pwDinner: 7}, "höchstens einmal am Tag"},
		{"two cooking times", 2, false, map[int64]int{pwBreakfast: 7}, "höchstens 2-mal am Tag"},
		{"three cooking times", 3, false, map[int64]int{}, ""},
		{"three cooking times, four meals", 3, true, map[int64]int{pwSnack: 7}, "höchstens 3-mal am Tag"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := pwInput(pwLibrary)
			if tc.snack {
				in = pwWithSnack(in)
			}
			in.State.Settings.BatchCooking = false
			in.State.Settings.MaxCookOccasionsPerDay = tc.limit
			prop, _ := pwPlan(t, in)
			assert.Equal(t, tc.empty, pwEmpty(in, prop), "meals left empty, per slot")
			assert.LessOrEqual(t, pwCooks(prop), tc.limit, "cooking times a day")
			cooked := map[string]plate.CellKey{}
			for _, ss := range prop.Sessions {
				cooked[ss.Key] = plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID}
			}
			for _, p := range prop.Plates {
				for _, c := range p.Components {
					if c.SessionKey != "" {
						assert.Equal(t, plate.CellKey{Date: p.Date, SlotID: p.SlotID}, cooked[c.SessionKey], "no leftovers: a meal eats what is cooked for it")
					}
				}
			}
			if tc.note == "" {
				assert.NotContains(t, prop.Own, "leer")
				return
			}
			assert.Contains(t, prop.Own, tc.note)
			in.Locale = "en"
			prop, _ = pwPlan(t, in)
			assert.Contains(t, prop.Own, "Meals left empty: ")
		})
	}
}

// A day the cooking-day limit has closed still cooks (an empty meal is worse
// than one more cooking day), and that cook is the lunch's too: before, the
// day's breakfast took it and the lunches of those days stayed empty.
func TestHeuristic_ClosedCookingDayCooksLunchNotBreakfast(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.BatchCooking = false
	in.MaxCookDays = 3
	prop, _ := pwPlan(t, in)
	assert.Equal(t, map[int64]int{pwBreakfast: 7, pwDinner: 7}, pwEmpty(in, prop), "meals left empty, per slot")
	assert.LessOrEqual(t, pwCooks(prop), 1, "cooking times a day")
	assert.Contains(t, prop.Own, "Mittag- und Abendessen gehen vor")
}

// The note says lunch and dinner come first only when they did: not on a week
// where a breakfast the user planned holds a day's cooking time.
func TestHeuristic_NoteDoesNotClaimLunchFirstBesideACookedBreakfast(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.BatchCooking = false
	one := 1.0
	first := pwCell(0, pwBreakfast)
	in.State.Plates = append(in.State.Plates, Plate{ID: 5, Date: first.Date, SlotID: first.SlotID, Eaters: 1, Components: []Component{{FoodID: pwOats, Portions: &one}}})
	in.Target.Cells = slices.DeleteFunc(in.Target.Cells, first.Equal)
	prop, _ := pwPlan(t, in)
	assert.Equal(t, map[int64]int{pwBreakfast: 6, pwLunch: 1, pwDinner: 7}, pwEmpty(in, prop), "meals left empty, per slot")
	assert.NotContains(t, prop.Own, "gehen vor")
}
