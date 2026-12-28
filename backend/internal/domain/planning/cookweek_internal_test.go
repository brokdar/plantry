package planning

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
)

// The week's cooking days (plan.max_cook_days_per_week, H2 too_many_cook_days)
// on the pw week, Saturday 2026-12-19 to Friday.

// pwCookDays names the days the plan cooks on.
func pwCookDays(in ChooseInput, prop Proposal) []string {
	var out []string
	for _, d := range newIndex(Merge(in.State, in.Target, prop), in.Target).cookDays() {
		out = append(out, d.Format("Mon"))
	}
	return out
}

func TestHeuristic_WeekCookDaysNoLimitPlansAsBefore(t *testing.T) {
	in := pwCold(pwWithSnack(pwInput(pwLibrary)), true)
	before, _ := pwPlan(t, in)
	in.State.Settings.MaxCookDaysPerWeek = 7
	after, _ := pwPlan(t, in)
	assert.Equal(t, before, after, "seven days plan byte for byte as no setting")
}

func TestHeuristic_WeekCookDaysStaysWithinTheLimit(t *testing.T) {
	for _, limit := range []int{1, 2, 3, 4, 5, 6} {
		for _, batch := range []bool{true, false} {
			t.Run(fmt.Sprintf("%d days, batch %t", limit, batch), func(t *testing.T) {
				in := pwInput(pwLibrary)
				in.State.Settings.BatchCooking = batch
				in.State.Settings.MaxCookDaysPerWeek, in.MaxCookDays = limit, limit
				in.State.coldCounts = true
				prop, ev := pwPlan(t, in)
				days := pwCookDays(in, prop)
				assert.LessOrEqual(t, len(days), limit, "%v", days)
				for _, is := range violations(ev.Issues) {
					assert.Equal(t, CodeMissingPlate, is.Code, "no rule breaks but the empty meals: %s %s", is.Code, is.Date)
				}
				merged := Merge(in.State, in.Target, prop)
				empty, line := emptyMeals(merged, in.Target), weekCookLine(merged, in.Target, "en")
				if len(empty) == 0 {
					assert.Empty(t, line)
					return
				}
				assert.Contains(t, line, fmt.Sprintf(`at most %d days a week ("Cooking days per week")`, limit), "the empty meals name the setting")
				assert.NotContains(t, prop.Notes, "beyond your limit", "no cooking day beyond the limit is claimed")
			})
		}
	}
}

// Three cooking days are spread, so that batches of three keep days reach the
// whole week: no lunch or dinner stays empty at its end.
func TestHeuristic_WeekCookDaysSpreadOverTheWeek(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek, in.MaxCookDays = 3, 3
	prop, _ := pwPlan(t, in)
	assert.Equal(t, []string{"Sat", "Mon", "Wed"}, pwCookDays(in, prop))
	for _, c := range emptyMeals(Merge(in.State, in.Target, prop), in.Target) {
		assert.Equal(t, pwBreakfast, c.SlotID, "%s has its lunch and dinner", c.Date.Weekday())
	}
}

// Half of the mains keep one day only. A cooking day that would leave the days
// up to the next one without a batch takes a main that keeps that long
// (feederFor), although the day's one cooking time is used.
func TestHeuristic_WeekCookDaysPicksAMainThatKeepsUntilTheNextCookingDay(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek, in.MaxCookDays = 3, 3
	short, long := 1, 3
	for id, f := range in.State.Foods {
		if f.Role == "main" {
			f.KeepDays = &long
			if id%2 == 0 {
				f.KeepDays = &short
			}
			in.State.Foods[id] = f
		}
	}
	prop, _ := pwPlan(t, in)
	assert.Len(t, pwCookDays(in, prop), 3)
	for _, c := range emptyMeals(Merge(in.State, in.Target, prop), in.Target) {
		assert.Equal(t, pwBreakfast, c.SlotID, "%s has its lunch and dinner", c.Date.Weekday())
	}
}

// Two cooking days (cook_days) under a limit of three: the two days cook, the
// limit adds none and closes none.
func TestHeuristic_WeekCookDaysOverFewerPossibleDays(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Profile.CookDays = pwSunWed
	in.State.coldCounts = true
	before, _ := pwPlan(t, in)
	in.State.Settings.MaxCookDaysPerWeek = 3
	after, _ := pwPlan(t, in)
	assert.Equal(t, before, after)
	assert.Subset(t, []string{"Sun", "Wed"}, pwCookDays(in, after))
}

// Kept meals already cook on three days: the run cooks on none of the others.
func TestHeuristic_WeekCookDaysCountsTheKeptCooks(t *testing.T) {
	one := 1.0
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek, in.MaxCookDays = 3, 3
	for i, day := range []int{1, 3, 5} {
		c := pwCell(day, pwDinner)
		in.State.Plates = append(in.State.Plates, Plate{ID: int64(i + 1), Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: int64(6 + i), Portions: &one}}})
	}
	prop, _ := pwPlan(t, in)
	assert.Equal(t, []string{"Sun", "Tue", "Thu"}, pwCookDays(in, prop))
}

func TestWeekCookLine_German(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek = 1
	one := 1.0
	c := pwCell(0, pwDinner)
	in.State.Plates = []Plate{{ID: 1, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}}}
	line := weekCookLine(in.State, Target{Cells: []plate.CellKey{pwCell(6, pwDinner)}}, "de")
	assert.True(t, strings.HasPrefix(line, "Du kochst höchstens an 1 Tagen pro Woche („Kochtage pro Woche“), und das sind schon Sa: "), line)
	assert.Contains(t, line, " bleibt leer.")
}

// Friday's kept dinner uses the day's one cooking time, and the week may not
// cook on another day: its empty lunch has the note, which names both settings.
func TestWeekCookLine_AnEmptyMealOnACookingDay(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek = 1
	one := 1.0
	for i, c := range in.Target.Cells {
		if !c.Equal(pwCell(6, pwLunch)) {
			food := int64(pwMuesli) // no cooking time
			if c.Equal(pwCell(6, pwDinner)) {
				food = 6
			}
			in.State.Plates = append(in.State.Plates, Plate{ID: int64(i + 1), Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: food, Portions: &one}}})
		}
	}
	in = pwCold(in, false)
	line := weekCookLine(in.State, in.Target, "en")
	assert.Contains(t, line, "Fri already do: Fri lunch stays empty. No batch cooked before could feed it")
	assert.Contains(t, line, `"Cooking sessions per day" is 1`)
	in.State.Settings.MaxCookDaysPerWeek = 2
	assert.Empty(t, weekCookLine(in.State, in.Target, "en"), "the limit leaves a cooking day")
}

func TestCheck_TooManyCookDays(t *testing.T) {
	one := 1.0
	fresh := func(id int64, day int, food int64) Plate {
		c := pwCell(day, pwDinner)
		return Plate{ID: id, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: food, Portions: &one}}}
	}
	four := []Plate{fresh(1, 0, 6), fresh(2, 1, 7), fresh(3, 3, 8), fresh(4, 5, 9)}
	tests := []struct {
		name  string
		limit int
		edit  func(s *State)
		want  []int64 // the plates marked
	}{
		{"within the limit", 4, func(*State) {}, nil},
		{"the latest day is beyond", 3, func(*State) {}, []int64{4}},
		{"every day beyond", 2, func(*State) {}, []int64{3, 4}},
		{"no limit", 7, func(*State) {}, nil},
		{"a hand-built state has none", 0, func(*State) {}, nil},
		{"a second meal of that day is marked too", 3, func(s *State) {
			p := fresh(5, 5, 7)
			p.SlotID = pwLunch
			s.Plates = append(s.Plates, p)
		}, []int64{5, 4}},
		{"a dish made without heat is no cooking day", 3, func(s *State) {
			s.Plates[3].Components[0].FoodID = pwMuesli
		}, nil},
		{"a routine meal is no cooking day", 3, func(s *State) {
			for i, c := range s.Cells {
				if c.Key().Equal(pwCell(5, pwDinner)) {
					s.Cells[i].Mode = availability.ModeRoutine
				}
			}
		}, nil},
		{"a cook of the week before does not count", 3, func(s *State) {
			s.Plates[3].Date = pwStart.AddDate(0, 0, -1)
		}, nil},
		{"a day without cooking has its own issue only", 3, func(s *State) {
			s.Profile.CookDays = profile.CookDaysOf([]int{5, 6, 1}) // not Thursday (3)
		}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := pwCold(pwInput(pwLibrary), false).State
			s.Cells, s.Plates = slices.Clone(s.Cells), nil
			for _, p := range four {
				p.Components = slices.Clone(p.Components)
				s.Plates = append(s.Plates, p)
			}
			s.Settings.MaxCookDaysPerWeek = tc.limit
			tc.edit(&s)
			// The target is Saturday alone: the week is judged whatever it is.
			var got []int64
			for _, is := range Check(s, Target{Cells: []plate.CellKey{pwCell(0, pwDinner)}}) {
				if is.Code != CodeTooManyCookDays {
					continue
				}
				assert.Equal(t, "H2", is.Rule)
				assert.Equal(t, SeverityViolation, is.Severity)
				assert.Equal(t, 4, is.Params["days"])
				assert.Equal(t, tc.limit, is.Params["limit"])
				assert.NotZero(t, paramID(is, "food_id"), "the issue names the dish")
				require.NotNil(t, is.PlateID)
				got = append(got, *is.PlateID)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

// Under the limit only the prompt names it, in the rule the checker holds the
// model to; seven days is the prompt without the setting.
func TestRenderPrompt_WeekCookDays(t *testing.T) {
	in := pwInput(pwLibrary)
	before := RenderPrompt(in)
	in.State.Settings.MaxCookDaysPerWeek = 7
	assert.Equal(t, before, RenderPrompt(in))
	in.State.Settings.MaxCookDaysPerWeek = 3
	p := RenderPrompt(in)
	assert.Contains(t, p, "H2 cook on at most 3 days of the week (too_many_cook_days)")
}

// A cook a removal moved to a day that did not cook takes the week's last
// cooking day: the replanned day could not cook. With a day left, or on a day
// that cooks anyway, it may stay.
func TestMovedOpenings(t *testing.T) {
	one := 1.0
	s := pwInput(pwLibrary).State
	mon, tue := pwCell(2, pwDinner), pwCell(3, pwDinner)
	s.Sessions = []Session{{CookSession: plate.CookSession{ID: 1, FoodID: 6, CookDate: tue.Date, CookSlotID: tue.SlotID, Portions: 2}}}
	s.Plates = []Plate{
		{ID: 1, Date: pwCell(0, pwDinner).Date, SlotID: pwDinner, Eaters: 1, Components: []Component{{FoodID: 7, Portions: &one}}},
		{ID: 2, Date: tue.Date, SlotID: tue.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one, SessionID: 1}}},
	}
	moved := []plate.AlsoChanged{{What: plate.AlsoCookMoved, SessionID: 1, Date: tue.Date.Format(time.DateOnly), FromDate: mon.Date.Format(time.DateOnly), FromSlotID: mon.SlotID}}
	s.Settings.MaxCookDaysPerWeek = 2
	assert.Equal(t, []string{tue.Date.Format(time.DateOnly)}, movedOpenings(s, moved))
	s.Settings.MaxCookDaysPerWeek = 3
	assert.Empty(t, movedOpenings(s, moved), "a cooking day is left")
	s.Settings.MaxCookDaysPerWeek = 2
	s.Plates = append(s.Plates, Plate{ID: 3, Date: tue.Date, SlotID: pwLunch, Eaters: 1, Components: []Component{{FoodID: 8, Portions: &one}}})
	assert.Empty(t, movedOpenings(s, moved), "Tuesday cooks anyway")
}
