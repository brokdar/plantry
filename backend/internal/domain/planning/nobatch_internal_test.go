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
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// Slots that take no batch of a lunch or dinner dish (State.NoBatch, H2
// no_batch_meal) on the pw week, Saturday 2026-12-19 to Friday.

func pwNoBatch(in ChooseInput, slots ...int64) ChooseInput {
	in.State.NoBatch = map[int64]bool{}
	for _, id := range slots {
		in.State.NoBatch[id] = true
	}
	return in
}

// Every combination of the setting with cooking days, days a week, short
// minutes, one or two cooking times, batch cooking and a day's dish limit: the
// run feeds no meal against its setting and breaks no other rule but the empty
// meals', it leaves no such lunch or dinner empty on a day that still could
// cook it or with a dish made without heat it never used, and it names the
// setting and the slot of each one left empty.
func TestHeuristic_NoBatchMealsNeverEatFromABatch(t *testing.T) {
	testhelper.Slow(t, "plans a week for every combination of settings; one goroutine, nothing for -race to find")
	type set struct {
		name  string
		slots []int64
	}
	sets := []set{
		{"dinner", []int64{pwDinner}},
		{"lunch", []int64{pwLunch}},
		{"breakfast and snack", []int64{pwBreakfast, pwSnack}},
		{"all but lunch", []int64{pwBreakfast, pwSnack, pwDinner}},
	}
	for _, s := range sets {
		for _, v := range pwVariants() {
			t.Run(s.name+", "+v.name, func(t *testing.T) {
				in := pwNoBatch(v.input(), s.slots...)
				prop, ev := pwPlan(t, in)
				for _, is := range violations(ev.Issues) {
					assert.Equal(t, CodeMissingPlate, is.Code, "no rule breaks but the empty meals: %s %s", is.Code, is.Date)
				}
				merged := Merge(in.State, in.Target, prop)
				x := newIndex(merged, in.Target)
				h := newPlanner(in)
				notes := strings.Join(savedPlanNotes(in, prop, prop), " ")
				bowls := slices.ContainsFunc(prop.Sessions, func(ss ProposedSession) bool { return ss.FoodID == pwBowl })
				for _, c := range noBatchEmpty(merged, in.Target) {
					full := x.mealOf(c.SlotID) == mealFull
					if full && merged.Profile.CookDays.Cooks(c.Date.Weekday()) && !x.weekFull(c.Date) && !merged.cookFull(c.Date, len(x.occasions[dayOf(c.Date)])) {
						assert.False(t, h.canCook(c), "%s %d could be cooked", c.Date.Weekday(), c.SlotID)
					}
					_, cold := in.State.Foods[pwBowl]
					assert.False(t, full && cold && !bowls, "%s %d stays empty beside an unused dish made without heat", c.Date.Weekday(), c.SlotID)
					assert.Contains(t, notes, "„Reste erlaubt“ ist für ")
					assert.Contains(t, notes, slotWord(merged, c.SlotID, "de"))
				}
			})
		}
	}
}

type pwVariant struct {
	name  string
	input func() ChooseInput
}

// pwVariants are the settings that meet in the property test.
func pwVariants() []pwVariant {
	var out []pwVariant
	for _, cooking := range []string{"every day", "Wed and Sun", "3 days a week", "short weekdays"} {
		for _, times := range []int{1, 2} {
			for _, o := range []struct {
				name        string
				batch, cold bool
				perDay      int
			}{{"cold dishes", true, true, 3}, {"cold dishes, a dish once a day", true, true, 1}, {"no cold dish", true, false, 3}, {"no batch cooking", false, false, 3}} {
				out = append(out, pwVariant{fmt.Sprintf("%s, %d a day, %s", cooking, times, o.name), func() ChooseInput {
					in := pwWithSnack(pwInput(pwLibrary))
					if o.cold {
						in = pwCold(in, true)
					}
					s := &in.State
					s.coldCounts = true
					s.Settings.BatchCooking, s.Settings.MaxCookOccasionsPerDay, s.Settings.MaxDishMealsPerDay = o.batch, times, o.perDay
					switch cooking {
					case "Wed and Sun":
						s.Profile.CookDays = pwSunWed
					case "3 days a week":
						s.Settings.MaxCookDaysPerWeek, in.MaxCookDays = 3, 3
					case "short weekdays":
						s.Settings.ChefOn = true
						s.Profile.MinutesWeekday = 15
					}
					return in
				}})
			}
		}
	}
	return out
}

// One issue per meal: a lunch or dinner that eats a main from a batch cooked at
// another meal (made without heat, or frozen, or that same day), a breakfast or
// snack with a main whoever cooks it. A dish cooked in its own cell, a side
// from a batch and a batch of a breakfast recipe are fine.
func TestCheck_NoBatchMeal(t *testing.T) {
	const batch, sides, oats = int64(1), int64(2), int64(3)
	one := 1.0
	from := func(food, session int64) Component {
		return Component{FoodID: food, SessionID: session, Portions: &one}
	}
	fresh := func(food int64) Component { return Component{FoodID: food, Portions: &one} }
	for _, c := range []struct {
		name  string
		cell  plate.CellKey
		comps []Component
		light bool
		food  int64 // 0: no issue
	}{
		{"leftover dinner", pwCell(1, pwDinner), []Component{from(pwBowl, batch), from(pwSalad, sides)}, false, pwBowl},
		{"dinner of the lunch's batch", pwCell(0, pwDinner), []Component{from(pwBowl, batch)}, false, pwBowl},
		{"its own cook", pwCell(0, pwLunch), []Component{from(pwBowl, batch)}, false, 0},
		{"cooked fresh", pwCell(1, pwDinner), []Component{fresh(1)}, false, 0},
		{"only the side from a batch", pwCell(1, pwDinner), []Component{fresh(1), from(pwSalad, sides)}, false, 0},
		{"leftover breakfast", pwCell(1, pwBreakfast), []Component{from(pwBowl, batch)}, true, pwBowl},
		{"dinner dish cooked at breakfast", pwCell(1, pwBreakfast), []Component{fresh(1)}, true, 1},
		{"oats from a batch", pwCell(1, pwBreakfast), []Component{from(pwOats, oats)}, false, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := pwNoBatch(pwCold(pwInput(pwLibrary), true), pwBreakfast, pwLunch, pwDinner)
			s := in.State
			for id, f := range map[int64]int64{batch: pwBowl, sides: pwSalad, oats: pwOats} {
				s.Sessions = append(s.Sessions, Session{CookSession: plate.CookSession{ID: id, FoodID: f, CookDate: pwStart, CookSlotID: pwLunch, Portions: 4}})
			}
			s.Plates = []Plate{{ID: 7, Date: c.cell.Date, SlotID: c.cell.SlotID, Eaters: 1, Components: c.comps}}
			var got []Issue
			for _, is := range Check(s, in.Target) {
				if is.Code == CodeNoBatchMeal {
					got = append(got, is)
				}
			}
			if c.food == 0 {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, "H2", got[0].Rule)
			assert.Equal(t, SeverityViolation, got[0].Severity)
			assert.Equal(t, int64(7), *got[0].PlateID)
			want := map[string]any{"food_id": c.food}
			if c.light {
				want["context"] = "light"
			}
			assert.Equal(t, want, got[0].Params)
			s.NoBatch = nil
			for _, is := range Check(s, in.Target) {
				assert.NotEqual(t, CodeNoBatchMeal, is.Code, "every slot takes batches by default")
			}
		})
	}
}

// "The big batch is for lunches": with two cooking times a day every meal is
// planned, every lunch but the first eats a batch, and with one the lunch
// leaves the day's cooking time to the dinner.
func TestHeuristic_NoBatchLunchesEatTheBatches(t *testing.T) {
	for _, times := range []int{1, 2} {
		in := pwNoBatch(pwCold(pwInput(pwLibrary), false), pwBreakfast, pwDinner)
		in.State.Settings.MaxCookOccasionsPerDay = times
		prop, _ := pwPlan(t, in)
		fresh := map[int64]int{}
		for _, p := range prop.Plates {
			if p.SlotID == pwBreakfast {
				continue
			}
			if i := slices.IndexFunc(prop.Sessions, func(ss ProposedSession) bool { return ss.Key == p.Components[0].SessionKey }); i < 0 ||
				(prop.Sessions[i].CookDate.Equal(p.Date) && prop.Sessions[i].CookSlotID == p.SlotID) {
				fresh[p.SlotID]++
			}
		}
		empty := pwEmpty(in, prop)
		assert.Equal(t, 2-times, empty[pwLunch], "Saturday's lunch has no batch before it")
		assert.Zero(t, empty[pwDinner])
		assert.Equal(t, 7, fresh[pwDinner], "every dinner is cooked for itself")
		assert.LessOrEqual(t, fresh[pwLunch], times, "the lunches eat batches")
	}
}

// One cooking time and a dinner that takes no batch: the day's breakfast and
// lunch leave it the cooking time, whatever a dish cooked for them would feed.
func TestHeuristic_BreakfastAndLunchLeaveTheCookToTheNoBatchDinner(t *testing.T) {
	var none []plate.CellKey
	for i := range 7 {
		for _, sl := range []int64{pwBreakfast, pwLunch, pwDinner} {
			if i != 1 {
				none = append(none, pwCell(i, sl))
			}
		}
	}
	in := pwNoBatch(pwCold(pwInput(pwLibrary, none...), true), pwDinner)
	in.State.coldCounts = true
	prop, ev := pwPlan(t, in)
	assert.Empty(t, violations(ev.Issues))
	assert.Empty(t, pwEmpty(in, prop), "every meal is planned")
	for _, ss := range prop.Sessions {
		assert.Equal(t, ss.CookSlotID == pwDinner, !in.State.Foods[ss.FoodID].NoHeat, "%s: only the dinner is cooked", in.State.Foods[ss.FoodID].Name)
	}
}

// The week's cooking days go to the days whose dinner no batch may feed.
func TestHeuristic_NoBatchDinnersTakeTheWeeksCookingDays(t *testing.T) {
	var none []plate.CellKey
	for i := range 7 {
		if i != 3 && i != 5 { // dinners on Tuesday and Thursday only
			none = append(none, pwCell(i, pwDinner))
		}
	}
	in := pwInput(pwLibrary, none...)
	in.State.Settings.MaxCookDaysPerWeek, in.MaxCookDays = 3, 3
	prop, _ := pwPlan(t, in)
	assert.Equal(t, []string{"Sat", "Mon", "Wed"}, pwCookDays(in, prop))
	in = pwNoBatch(in, pwDinner)
	prop, _ = pwPlan(t, in)
	assert.Equal(t, []string{"Sat", "Tue", "Thu"}, pwCookDays(in, prop))
	assert.Zero(t, pwEmpty(in, prop)[pwDinner])
}

// A batch for the days before next week's first cooking day counts only the
// meals it may feed.
func TestCarryAhead_NoBatchMealsAddNoPortions(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Profile.CookDays, in.State.Settings.MaxDishMealsPerWeek = pwSunWed, 5
	for i := range 2 {
		in.State.Ahead = append(in.State.Ahead, pwCell(6+i, pwLunch), pwCell(6+i, pwDinner))
	}
	left := func(in ChooseInput) (float64, string) {
		wed := pwCell(4, pwDinner)
		prop := carryAhead(in.State, in.Target, Proposal{
			Sessions: []ProposedSession{{Key: "s1", FoodID: 1, CookDate: wed.Date, CookSlotID: wed.SlotID, Portions: 1}},
			Plates:   []ProposedPlate{{Date: wed.Date, SlotID: wed.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 1, Portions: 1, SessionKey: "s1"}}}},
		})
		return prop.Sessions[0].Portions - 1, strings.Join(carryLines(Merge(in.State, in.Target, prop), in.Target, "en"), " ")
	}
	n, line := left(in)
	assert.InDelta(t, 4, n, 0)
	assert.Contains(t, line, "dinner")
	n, line = left(pwNoBatch(in, pwDinner))
	assert.InDelta(t, 2, n, 0)
	assert.Contains(t, line, "Fri lunch and Sat lunch")
	assert.NotContains(t, line, "Fri dinner")
}

// A day planned again cooks nothing for next week's meals that a saved batch
// already has portions for.
func TestCarryAhead_SavedPortionsFeedTheNextWeekFirst(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Profile.CookDays = pwSunWed
	in.State.Ahead = []plate.CellKey{pwCell(7, pwLunch), pwCell(7, pwDinner)}
	fri := pwCell(6, pwDinner)
	plan := func(saved float64) (float64, string) {
		thu := pwCell(5, pwDinner)
		in.State.Sessions = []Session{{CookSession: plate.CookSession{ID: 1, FoodID: 6, CookDate: thu.Date, CookSlotID: thu.SlotID, Portions: saved}}}
		prop := carryAhead(in.State, in.Target, Proposal{
			Sessions: []ProposedSession{{Key: "s1", FoodID: 1, CookDate: fri.Date, CookSlotID: fri.SlotID, Portions: 1}},
			Plates:   []ProposedPlate{{Date: fri.Date, SlotID: fri.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 1, Portions: 1, SessionKey: "s1"}}}},
		})
		return prop.Sessions[0].Portions - 1, strings.Join(carryLines(Merge(in.State, in.Target, prop), in.Target, "en"), " ")
	}
	n, line := plan(2)
	assert.Zero(t, n, "Thursday's batch has both meals")
	assert.Empty(t, line)
	n, line = plan(1)
	assert.InDelta(t, 1, n, 0)
	assert.Contains(t, line, "is enough for next week's Sat dinner too", "Thursday's batch spoils first and feeds the first meal, Friday's the next")
}

// Where no planned slot takes a batch, a cook feeds one meal: it gets the
// minutes of its day, not those of a batch cooking day.
func TestNoBatch_ACookThatFeedsNoOtherMealIsNoBatchDay(t *testing.T) {
	in := pwInput(pwLibrary)
	f := in.State.Foods[1] // a batch of four
	assert.Equal(t, 4, in.State.householdPlates(f))
	assert.Equal(t, 4, newPlanner(in).batchPlates(f, pwCell(2, pwDinner)))
	in = pwNoBatch(in, pwDinner)
	assert.Equal(t, 4, in.State.householdPlates(f), "the lunches still eat it")
	in = pwNoBatch(in, pwBreakfast, pwLunch, pwDinner)
	assert.Equal(t, 1, in.State.householdPlates(f))
	assert.Equal(t, 1, newPlanner(in).batchPlates(f, pwCell(2, pwDinner)))
	oats := in.State.Foods[pwOats]
	oats.ReferencePortions = 3
	assert.Equal(t, 3, in.State.householdPlates(oats), "a batch of oats still feeds breakfasts")
	assert.Equal(t, 1, newIndex(in.State, in.Target).cookPlates(cookEvent{foodID: 1, cell: pwCell(2, pwDinner), session: -1}))
}

// A breakfast on a day without cooking takes a recipe made without heat. With
// three of them they come again within the variety weeks, whatever breakfast
// recipes the library has that need heat, and break no rule.
func TestHeuristic_NoBatchBreakfastsRepeatTheRecipesWithoutHeat(t *testing.T) {
	lib := slices.Clone(pwLibrary)
	for i := range 10 {
		lib = append(lib, pwRecipe{int64(100 + i), fmt.Sprintf("Porridge %d", i), food.RoleStandalone, 1, 400, "vegetarian"})
	}
	in := pwNoBatch(pwCold(pwInput(lib), false), pwBreakfast)
	sameDay := 0
	for id, f := range in.State.Foods {
		if f.Role == food.RoleStandalone {
			f.KeepDays = &sameDay
			in.State.Foods[id] = f
		}
	}
	in.State.Profile.CookDays = pwSunWed
	in.State.coldCounts = true
	prop, ev := pwPlan(t, in)
	assert.Zero(t, pwEmpty(in, prop)[pwBreakfast])
	saved := in.State
	saved.coldCounts = false
	for _, is := range append(violations(ev.Issues), violations(Check(Merge(saved, in.Target, prop), in.Target))...) {
		assert.Equal(t, CodeMissingPlate, is.Code, "%v", is.Params)
	}
}

// The note on an empty breakfast blames the variety weeks, not the cooking days,
// where every recipe made without heat was on the plan in them.
func TestNoBatchLines_NameTheVarietyWeeks(t *testing.T) {
	mon := []plate.CellKey{pwCell(2, pwBreakfast)}
	line := func(in ChooseInput, lang string) string {
		in = pwNoBatch(in, pwBreakfast)
		in.State.Profile.CookDays = pwSunWed
		return strings.Join(newPlanner(in).noBatchLines(in.State, in.Target, mon, lang), " ")
	}
	fresh := pwCold(pwInput(pwLibrary), false)
	assert.Contains(t, line(fresh, "en"), "You cook on Wed and Sun only.")
	used := pwCold(pwInput(pwLibrary), false)
	eaten := pwStart.AddDate(0, 0, -5)
	for id, f := range used.State.Foods {
		if f.NoHeat {
			f.LastEaten = &eaten
			used.State.Foods[id] = f
		}
	}
	got := line(used, "en")
	assert.Contains(t, got, "Every recipe made without heat that fits there was already on the plan in the last 3 weeks.")
	assert.NotContains(t, got, "You cook on")
	assert.Contains(t, line(used, "de"), "Jedes Rezept ohne Kochen, das dort passt, stand in den letzten 3 Wochen schon auf dem Plan.")
	got = line(pwInput(pwLibrary), "en")
	assert.Contains(t, got, "You cook on Wed and Sun only.")
	assert.NotContains(t, got, "made without heat that fits")
}

// The model is told of the slots only when one takes no batch.
func TestRenderPrompt_NamesTheMealsWithoutBatches(t *testing.T) {
	in := pwInput(pwLibrary)
	assert.NotContains(t, RenderPrompt(in), "no_batch_meal")
	p := RenderPrompt(pwNoBatch(in, pwBreakfast, pwDinner))
	assert.Contains(t, p, "H2 the user lets no batch of a lunch or dinner dish feed these meals (no_batch_meal): dinner eats no leftovers: ")
	assert.Contains(t, p, "; breakfast holds standalone recipes only (a batch of one is fine), never a main, neither as leftovers nor cooked there.\n")
}

// The model is not told to put leftovers on a meal that takes no batch, but on
// the others.
func TestRepair_NoLeftoversForTheMealsWithoutBatches(t *testing.T) {
	mon, tue := pwCell(2, 0).Date, pwCell(3, 0).Date
	fresh := func(id int64, d time.Time, slotID int64) ProposedPlate {
		return ProposedPlate{Date: d, SlotID: slotID, Eaters: 1, Components: []ProposedComponent{{FoodID: id, Portions: 1}}}
	}
	texts := func(in ChooseInput, plates ...ProposedPlate) string {
		prop := Proposal{Plates: plates}
		merged := Merge(in.State, in.Target, prop)
		r := newRepairer(in, prop)
		out := cookingHints(in, merged)
		for _, is := range Check(merged, in.Target) {
			if is.Rule == "H2" {
				out = append(out, r.describe(is, map[string]bool{}))
			}
		}
		return strings.Join(out, "\n")
	}
	for _, noBatch := range []bool{false, true} {
		in := pwInput(pwLibrary)
		if noBatch {
			in = pwNoBatch(in, pwDinner)
		}
		in.State.Settings.MaxCookDaysPerWeek = 1
		over := texts(in, fresh(1, mon, pwDinner), fresh(2, tue, pwDinner))
		in.State.Settings.MaxCookDaysPerWeek = 0
		twice := texts(in, fresh(1, mon, pwLunch), fresh(2, mon, pwDinner))
		in.State.Profile.CookDays = pwSunWed
		off := texts(in, fresh(1, mon, pwDinner))
		if !noBatch {
			for _, s := range []string{over, off} {
				assert.Contains(t, s, "eat leftovers of a batch cooked on")
			}
			assert.NotContains(t, twice, "No leftovers")
			continue
		}
		assert.Contains(t, over, "Fix: choose a recipe made without heat, since no leftovers may feed this meal, or let another day cook nothing.")
		assert.Contains(t, off, "Fix: choose a recipe made without heat, since no leftovers may feed this meal.")
		assert.Contains(t, off, "No leftovers of a lunch or dinner dish may feed dinner: choose a dish made without heat there.")
		for _, s := range []string{over, off} {
			assert.NotContains(t, strings.ToLower(s), "eat leftovers")
		}
		assert.Contains(t, twice, "may feed dinner: choose a dish made without heat there, or cook there and let the other meals eat leftovers.")
		assert.Contains(t, twice, "may feed dinner: cook on that very cell, or choose a recipe made without heat there.")
	}
}

// A day replan that saves nothing says that the setting keeps a batch away and
// what else is missing, and no longer that no batch reaches the day.
func TestEmptyDayMeals_NamesTheMealWithoutBatches(t *testing.T) {
	in := pwNoBatch(pwInput(pwLibrary), pwDinner)
	in.State.Profile.CookDays = pwSunWed
	mon := pwCell(2, pwDinner)
	for i, c := range in.State.Cells {
		if !c.Key().Equal(mon) {
			in.State.Cells[i].Mode = availability.ModeNone
		}
	}
	why := func(locale string) string {
		in.State.Profile.Locale = locale
		return emptyDayMeals(in.State, Target{Cells: []plate.CellKey{mon}}, mon.Date, nil, false)
	}
	assert.Equal(t, `Monday dinner would stay empty ("Takes leftovers" is off for it and you do not cook on this day)`, why("en"))
	assert.Equal(t, `Montag Abendessen bliebe leer („Reste erlaubt“ ist dafür aus, und an diesem Tag kochst du nicht)`, why("de"))
}

// Saturday's lunch eats last week's batch and its dinner needs the day's one
// cooking time: the breakfast, which may eat batches, cooks no dish then (it
// would feed neither) and is made without heat.
func TestHeuristic_ABreakfastLeavesTheCookToTheNoBatchDinner(t *testing.T) {
	in := pwNoBatch(pwInput(pwLibrary), pwDinner)
	in.State.Settings.MaxCookOccasionsPerDay = 1
	in.State.coldCounts = true
	oats := in.State.Foods[pwOats]
	oats.NoHeat = true
	oneP := 1.0
	in.State.Foods[pwOats] = oats
	in.State.Sessions = []Session{{CookSession: plate.CookSession{ID: 1, FoodID: 6, CookDate: pwStart.AddDate(0, 0, -1), CookSlotID: pwDinner, Portions: 2}}}
	in.State.Plates = append(in.State.Plates, Plate{ID: 1, Date: pwStart.AddDate(0, 0, -1), SlotID: pwDinner, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &oneP, SessionID: 1}}})
	prop, ev := pwPlan(t, in)
	assert.Empty(t, violations(ev.Issues))
	assert.Empty(t, pwEmpty(in, prop), "every meal is planned")
}
