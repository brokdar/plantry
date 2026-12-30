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
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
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
	t.Parallel()
	in := pwCold(pwWithSnack(pwInput(pwLibrary)), true)
	before, _ := pwPlan(t, in)
	in.State.Settings.MaxCookDaysPerWeek = 7
	after, _ := pwPlan(t, in)
	assert.Equal(t, before, after, "seven days plan byte for byte as no setting")
}

func TestHeuristic_WeekCookDaysStaysWithinTheLimit(t *testing.T) {
	testhelper.Slow(t, "plans a week for every limit with and without batches; one goroutine, nothing for -race to find")
	t.Parallel()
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
				empty, line := emptyMeals(merged, in.Target), weekCookLine(merged, in.Target, "en", len(newPlanner(in).s.closed) > 0)
				if len(empty) == 0 {
					assert.Empty(t, line)
					return
				}
				want := fmt.Sprintf(`You cook on at most %d days a week ("Cooking days per week").`, limit)
				if limit == 1 {
					want = `You cook on at most 1 day a week ("Cooking days per week").`
				}
				assert.Contains(t, line, want, "the empty meals name the setting")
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
	t.Parallel()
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

// Two cooking days feed the week only with the few mains that keep four days:
// a cook forced for the next day is forced again for the one after it. Once
// those mains were eaten last week, no dish repeats (H8 would refuse the whole
// plan): the meals stay empty.
func TestHeuristic_WeekCookDaysForcesACookForTheLastDayItFeeds(t *testing.T) {
	for _, eaten := range []bool{false, true} {
		t.Run(fmt.Sprintf("eaten last week %t", eaten), func(t *testing.T) {
			in := pwInput(pwLibrary)
			in.State.Settings.MaxCookDaysPerWeek, in.MaxCookDays = 2, 2
			in.State.coldCounts = true
			lastWeek := pwStart.AddDate(0, 0, -5)
			for id, f := range in.State.Foods {
				if f.Role != "main" {
					continue
				}
				keep := []int{4, 1, 1, 2}[id%4]
				f.Favorite = keep < 4 // picked first: a cook is forced for one more day, then for the last
				if f.KeepDays = &keep; keep == 4 && eaten {
					f.LastEaten = &lastWeek
				}
				in.State.Foods[id] = f
			}
			prop, ev := pwPlan(t, in)
			assert.Len(t, pwCookDays(in, prop), 2)
			for _, is := range violations(ev.Issues) {
				assert.Equal(t, CodeMissingPlate, is.Code, "%s %s", is.Code, is.Date)
			}
			n := 0
			for _, c := range emptyMeals(Merge(in.State, in.Target, prop), in.Target) {
				if c.SlotID != pwBreakfast {
					n++
				}
			}
			assert.Equal(t, eaten, n > 0, "%d lunches and dinners are empty", n)
		})
	}
}

// Two cooking days (cook_days) under a limit of three: the two days cook, the
// limit adds none and closes none.
func TestHeuristic_WeekCookDaysOverFewerPossibleDays(t *testing.T) {
	t.Parallel()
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

// pwMinutes gives the pw week the kitchen minutes of each day, Monday first,
// with the Chef on: a recipe takes 30 minutes, so none can be cooked on a day
// under that. monday moves the week to a Monday start.
func pwMinutes(minutes []int, monday bool, limit int) ChooseInput {
	in := pwInput(pwLibrary)
	s := &in.State
	if monday {
		s.Window.Start, s.Window.End, s.Today = s.Window.Start.AddDate(0, 0, 2), s.Window.End.AddDate(0, 0, 2), s.Today.AddDate(0, 0, 2)
		for i := range s.Cells {
			s.Cells[i].Date = s.Cells[i].Date.AddDate(0, 0, 2)
			in.Target.Cells[i].Date = in.Target.Cells[i].Date.AddDate(0, 0, 2)
		}
	}
	s.Profile.MinutesByDay, s.Settings.ChefOn, s.coldCounts = minutes, true, true
	s.Settings.MaxCookDaysPerWeek = limit
	if limit < 7 {
		in.MaxCookDays = limit
	}
	return in
}

// Every limit with every shape of the kitchen's minutes: the week keeps to it,
// and one more cooking day never leaves more meals empty.
func TestHeuristic_WeekCookDaysAndMinutesByDay(t *testing.T) {
	testhelper.Slow(t, "plans 224 weeks, every cooking-day limit with every shape of the minutes; one goroutine, nothing for -race to find")
	short, long := 1, 4
	for _, minutes := range [][]int{
		{60, 60, 60, 60, 60, 60, 60}, {15, 60, 15, 60, 60, 60, 60}, {15, 15, 90, 15, 15, 60, 90}, {25, 25, 25, 25, 25, 60, 60},
	} {
		for i := range 8 {
			monday, batch, mixedKeep := i&1 > 0, i&2 > 0, i&4 > 0
			t.Run(fmt.Sprintf("%v monday %t batch %t mixed keep days %t", minutes, monday, batch, mixedKeep), func(t *testing.T) {
				t.Parallel()
				before := -1
				for limit := 1; limit <= 7; limit++ {
					in := pwMinutes(minutes, monday, limit)
					in.State.Settings.BatchCooking = batch
					for id, f := range in.State.Foods {
						if f.KeepDays = &long; id%2 == 0 {
							f.KeepDays = &short
						}
						if mixedKeep {
							in.State.Foods[id] = f
						}
					}
					prop, _ := pwPlan(t, in)
					days, empty := pwCookDays(in, prop), len(emptyMeals(Merge(in.State, in.Target, prop), in.Target))
					assert.LessOrEqual(t, len(days), limit, "%v", days)
					if before >= 0 {
						assert.LessOrEqual(t, empty, before, "limit %d (%v) against %d", limit, days, limit-1)
					}
					before = empty
				}
			})
		}
	}
}

// Mondays and Wednesdays are too short for every recipe: neither takes one of
// the three cooking days, and the week has every meal.
func TestHeuristic_WeekCookDaysSkipADayNothingCanBeCookedOn(t *testing.T) {
	in := pwMinutes([]int{15, 60, 15, 60, 60, 60, 60}, false, 3)
	prop, _ := pwPlan(t, in)
	assert.Equal(t, []string{"Sat", "Tue", "Thu"}, pwCookDays(in, prop))
	assert.Empty(t, emptyMeals(Merge(in.State, in.Target, prop), in.Target))

	in = pwMinutes([]int{25, 25, 25, 25, 25, 60, 60}, false, 3)
	in.State.Settings.BatchCooking = false
	prop, _ = pwPlan(t, in)
	assert.Equal(t, []string{"Sat", "Sun"}, pwCookDays(in, prop), "both days with time cook")
}

// A day too short for every recipe eats a batch of another day, also with no
// limit: before, it stayed empty beside a batch that could have cooked more.
func TestHeuristic_ADayTooShortToCookEatsABatch(t *testing.T) {
	in := pwMinutes([]int{15, 15, 90, 15, 15, 60, 90}, false, 7)
	prop, _ := pwPlan(t, in)
	assert.Equal(t, []string{"Sat", "Sun", "Wed"}, pwCookDays(in, prop))
	assert.Empty(t, emptyMeals(Merge(in.State, in.Target, prop), in.Target))
}

// Of the picks that feed the week the days with the most minutes cook, and the
// days that cook already count first.
func TestCloseDays_PrefersTheDaysWithTime(t *testing.T) {
	testhelper.Slow(t, "plans a week per case; one goroutine, nothing for -race to find")
	t.Parallel()
	minutes := []int{15, 15, 90, 15, 15, 60, 90}
	one := 1.0
	pin := func(day int) func(*ChooseInput) {
		return func(in *ChooseInput) {
			c := pwCell(day, pwDinner)
			in.State.Plates = append(in.State.Plates, Plate{ID: 1, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}})
		}
	}
	for _, tc := range []struct {
		name  string
		limit int
		edit  func(*ChooseInput)
		want  []string
	}{
		{"three days", 3, func(*ChooseInput) {}, []string{"Sat", "Sun", "Wed"}},
		{"two days", 2, func(*ChooseInput) {}, []string{"Sat", "Wed"}},
		{"Tuesday is kept", 3, pin(3), []string{"Sat", "Tue", "Wed"}},
		{"even without minutes", 3, func(in *ChooseInput) { in.State.Profile.MinutesByDay = nil }, []string{"Sat", "Mon", "Wed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := pwMinutes(minutes, false, tc.limit)
			in.State.Settings.ChefOn = false // every day may cook, the short ones over their time
			tc.edit(&in)
			prop, _ := pwPlan(t, in)
			assert.Equal(t, tc.want, pwCookDays(in, prop))
		})
	}
}

// Two days cook under a limit of three, the third was not needed or could not
// cook: the note still explains the meals of the days the limit closed, and
// leaves the ones the minutes stop to their own note.
func TestWeekCookLine_UnderTheLimit(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek = 3
	one := 1.0
	for i, day := range []int{0, 1} {
		c := pwCell(day, pwDinner)
		in.State.Plates = append(in.State.Plates, Plate{ID: int64(i + 1), Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: int64(6 + i), Portions: &one}}})
	}
	thu, fri := pwCell(5, pwDinner), pwCell(6, pwDinner)
	line := weekCookLine(in.State, Target{Cells: []plate.CellKey{thu, fri}}, "en", true, thu)
	assert.Contains(t, line, "The week cooks on Sat and Sun: Fri dinner stays empty.")

	in = pwMinutes([]int{15, 15, 90, 15, 15, 60, 90}, true, 2)
	prop, _ := pwPlan(t, in)
	notes := strings.Join(savedPlanNotes(in, prop, prop), "\n")
	assert.NotContains(t, notes, "Kochtage pro Woche", "Monday is empty for its 15 minutes, no other limit would feed it")
	assert.Contains(t, prop.Notes, "Kein Rezept für Montag Mittagessen passt in deine 15 Minuten Kochzeit")
}

// The wish's five days are not the setting's three: the note names the wish,
// and one line says why the week cooks on more days than the setting.
func TestWeekCookNotes_AWishOverTheSetting(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek, in.State.WishCookDays = 1, 2
	one := 1.0
	for i, day := range []int{0, 1} {
		c := pwCell(day, pwDinner)
		in.State.Plates = append(in.State.Plates, Plate{ID: int64(i + 1), Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: int64(6 + i), Portions: &one}}})
	}
	last := Target{Cells: []plate.CellKey{pwCell(6, pwDinner)}}
	assert.True(t, strings.HasPrefix(weekCookLine(in.State, last, "en", false), "Your wish allows at most 2 days this week. The week cooks on Sat and Sun: "))
	assert.True(t, strings.HasPrefix(weekCookLine(in.State, last, "de", false), "Dein Wunsch erlaubt diese Woche Kochen an höchstens 2 Tagen. "))
	assert.Equal(t, `The week cooks on 2 days because your wish allows up to 2; your setting "Cooking days per week" is 1, so the plan marks the meals beyond it.`, weekWishLine(in.State, "en"))
	assert.Contains(t, weekWishLine(in.State, "de"), "Diese Woche wird an 2 Tagen gekocht, weil dein Wunsch bis zu 2 erlaubt")
	in.State.Settings.MaxCookDaysPerWeek = 3
	assert.Empty(t, weekWishLine(in.State, "en"), "a wish under the setting lifts nothing")
}

// A dish repeats because the week may cook on no other day: the note does not
// blame the day's cooking sessions.
func TestSameDishReason_TheWeeksLimit(t *testing.T) {
	in := pwInput(pwLibrary)
	one := 1.0
	c := pwCell(0, pwDinner)
	in.State.Plates = []Plate{{ID: 1, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}}}
	in.State.Settings.MaxCookDaysPerWeek, in.State.Settings.MaxCookOccasionsPerDay = 1, 1
	x := newIndex(in.State, in.Target)
	sun := pwCell(1, pwDinner).Date
	assert.Contains(t, x.kitchenSameDishReason(sun, "en"), "the week may not cook on another day")
	assert.NotContains(t, x.kitchenSameDishReason(sun, "en"), "once")
	assert.Contains(t, x.kitchenSameDishReason(sun, "de"), "die Woche darf an keinem weiteren Tag kochen")
	assert.Contains(t, x.noDistinctReason(sun, 1), "the week may not cook on another day")
	assert.NotContains(t, x.kitchenSameDishReason(c.Date, "en"), "another day", "Saturday cooks already: its sessions are the reason")
}

func TestWeekCookLine_German(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.MaxCookDaysPerWeek = 1
	one := 1.0
	c := pwCell(0, pwDinner)
	in.State.Plates = []Plate{{ID: 1, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}}}
	line := weekCookLine(in.State, Target{Cells: []plate.CellKey{pwCell(6, pwDinner)}}, "de", false)
	assert.True(t, strings.HasPrefix(line, "Du kochst an höchstens einem Tag pro Woche („Kochtage pro Woche“). Gekocht wird am Sa: Fr Abendessen bleibt leer."), line)
	in.State.Settings.MaxCookDaysPerWeek = 2
	line = weekCookLine(in.State, Target{Cells: []plate.CellKey{pwCell(6, pwDinner)}}, "de", true)
	assert.True(t, strings.HasPrefix(line, "Du kochst an höchstens 2 Tagen pro Woche"), line)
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
	line := weekCookLine(in.State, in.Target, "en", false)
	assert.Contains(t, line, "The week cooks on Fri: Fri lunch stays empty. No batch cooked before could feed it")
	assert.Contains(t, line, `"Cooking sessions per day" is 1`)
	in.State.Settings.MaxCookDaysPerWeek = 2
	assert.Empty(t, weekCookLine(in.State, in.Target, "en", false), "the limit leaves a cooking day")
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
