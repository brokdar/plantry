package planning

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// S12 dish_repeats_in_day (plan.max_dish_meals_per_day) on the pw week,
// Saturday 2026-12-19 to Friday.

// pwDay puts dishes on the first day's slots under the day's limit.
func pwDay(limit int, dishes map[int64]int64) State {
	one := 1.0
	s := pwWithSnack(pwInput(pwLibrary)).State
	s.Settings.MaxDishMealsPerDay = limit
	for _, sl := range []int64{pwBreakfast, pwLunch, pwSnack, pwDinner} {
		if id := dishes[sl]; id != 0 {
			c := pwCell(0, sl)
			s.Plates = append(s.Plates, Plate{ID: 100 + sl, Date: c.Date, SlotID: sl, Eaters: 1, Components: []Component{{FoodID: id, Portions: &one, Position: plate.PositionMain}}})
		}
	}
	return s
}

// dayRepeatSlots are the slots S12 names.
func dayRepeatSlots(s State) []int64 {
	out := []int64{}
	for _, is := range newIndex(s, WindowTarget(s)).dayDishIssues() {
		out = append(out, *is.SlotID)
	}
	return out
}

func TestDayDish_NamesEachMealBeyondTheLimit(t *testing.T) {
	thrice := map[int64]int64{pwBreakfast: 6, pwLunch: 6, pwDinner: 6}
	for _, tc := range []struct {
		name   string
		limit  int
		dishes map[int64]int64
		want   []int64
	}{
		{"one a day", 1, thrice, []int64{pwLunch, pwDinner}},
		{"two a day", 2, thrice, []int64{pwDinner}},
		{"three a day is no limit", 3, map[int64]int64{pwBreakfast: 6, pwLunch: 6, pwSnack: 6, pwDinner: 6}, []int64{}},
		{"unset is no limit", 0, thrice, []int64{}},
		{"a breakfast recipe counts too", 1, map[int64]int64{pwBreakfast: pwOats, pwSnack: pwOats, pwLunch: 6}, []int64{pwSnack}},
		{"different dishes", 1, map[int64]int64{pwLunch: 6, pwDinner: 1}, []int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, dayRepeatSlots(pwDay(tc.limit, tc.dishes)))
		})
	}
}

func TestDayDish_IssueSaysTheMealAndTheDish(t *testing.T) {
	s := pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 6})
	issues := BoardSoftIssues(s, Evaluate(s, WindowTarget(s)).Issues)
	var got []Issue
	for _, is := range issues {
		if is.Code == CodeDishDayRepeats {
			got = append(got, is)
		}
	}
	require.Len(t, got, 1, "the board shows it")
	is := got[0]
	assert.Equal(t, "S12", is.Rule)
	assert.Equal(t, SeveritySoft, is.Severity)
	assert.Equal(t, "2026-12-19", is.Date)
	assert.Equal(t, 100+pwDinner, *is.PlateID)
	assert.Equal(t, map[string]any{"food_id": int64(6), "name": "Lentil stew", "meals": 2, "max": 1}, is.Params)
}

func TestDayDish_CountsVariantsSidesRoutinesAndDays(t *testing.T) {
	both := map[int64]int64{pwLunch: 6, pwDinner: 6}

	s := pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 1})
	for _, id := range []int64{1, 6} {
		f := s.Foods[id]
		f.VariantGroup = 9
		s.Foods[id] = f
	}
	assert.Equal(t, []int64{pwDinner}, dayRepeatSlots(s), "a variant group is one dish")

	s = pwDay(1, both)
	s.Plates[0].Confirmed, s.Plates[1].Confirmed = true, true
	assert.Equal(t, []int64{pwDinner}, dayRepeatSlots(s), "pinned meals count")

	one := 1.0
	s = pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 1})
	s.Plates[1].Components = append(s.Plates[1].Components, Component{FoodID: 6, Portions: &one, Position: plate.PositionSide})
	assert.Empty(t, dayRepeatSlots(s), "a side is not the meal's dish")

	s = pwDay(1, both)
	s.Plates[1].Date = s.Plates[1].Date.AddDate(0, 0, 1)
	assert.Empty(t, dayRepeatSlots(s), "two days")

	s = pwDay(1, both)
	for i, c := range s.Cells {
		if c.Date.Equal(pwStart) && c.SlotID == pwDinner {
			s.Cells[i].Mode = availability.ModeRoutine
		}
	}
	assert.Equal(t, []int64{pwLunch}, dayRepeatSlots(s), "a routine meal counts and is never the one named")
}

// A guard compares soft issues by softKey: another dish on the same meals opens
// nothing, one more meal does.
func TestDayDish_SoftKeyIsTheMeal(t *testing.T) {
	was := softKeys(newIndex(pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 6}), Target{}).dayDishIssues())
	for _, is := range newIndex(pwDay(1, map[int64]int64{pwLunch: 1, pwDinner: 1}), Target{}).dayDishIssues() {
		assert.True(t, was[softKey(is)])
	}
	more := newIndex(pwDay(1, map[int64]int64{pwBreakfast: 6, pwLunch: 6, pwDinner: 6}), Target{}).dayDishIssues()
	require.Len(t, more, 2)
	assert.False(t, was[softKey(more[0])])
}

// pwDayLimit is the pw week under the day's dish limit, with the plan's cost.
func pwDayLimit(t *testing.T, in ChooseInput, limit int) (Proposal, dayCost) {
	t.Helper()
	in.State.Settings.MaxDishMealsPerDay = limit
	in.State.coldCounts = true
	prop, err := Heuristic{}.Choose(context.Background(), in)
	require.NoError(t, err)
	in.State.Settings.MaxDishMealsPerDay = 1
	return prop, dayCostOf(in, prop, true)
}

func TestHeuristic_DayLimitThreePlansAsBefore(t *testing.T) {
	in := pwCold(pwWithSnack(pwInput(pwLibrary)), true)
	before, _ := pwDayLimit(t, in, 0)
	after, _ := pwDayLimit(t, in, 3)
	assert.Equal(t, before, after)
}

// A day eats a dish less often and nothing ranked higher pays for it, with and
// without breakfast recipes made without heat, whatever the cooking times are.
func TestHeuristic_DayLimitSpreadsADishAtNoCost(t *testing.T) {
	testhelper.Slow(t, "plans 24 weeks to compare them; one goroutine, nothing for -race to find")
	t.Parallel()
	for _, tc := range []struct {
		name string
		in   func() ChooseInput
	}{
		{"mains only", func() ChooseInput { return pwInput(pwWithout(pwOats)) }},
		{"a breakfast recipe", func() ChooseInput { return pwInput(pwLibrary) }},
		{"recipes made without heat", func() ChooseInput { return pwCold(pwWithSnack(pwInput(pwLibrary)), false) }},
	} {
		for _, times := range []int{1, 2} {
			for _, limit := range []int{1, 2} {
				t.Run(fmt.Sprintf("%s, %d cooking times, limit %d", tc.name, times, limit), func(t *testing.T) {
					in := tc.in()
					in.State.Settings.MaxCookOccasionsPerDay = times
					_, free := pwDayLimit(t, in, 3)
					prop, got := pwDayLimit(t, in, limit)
					require.Positive(t, free.repeats, "the week repeats without the limit")
					if limit == 1 {
						assert.Less(t, got.repeats, free.repeats)
					}
					assert.Empty(t, got.lost(free))
					assert.Empty(t, pwEmpty(in, prop))
				})
			}
		}
	}
}

// Each means of the walk on its own. The portions of a batch go to different
// days (spreadsPast), a snack takes another breakfast recipe cooked ahead than the
// breakfast (lightAhead), and a breakfast or snack is one made without heat
// before it is the dish of the day's lunch and dinner (coldInstead).
func TestHeuristic_DayLimitMeans(t *testing.T) {
	t.Parallel()
	eats := func(in ChooseInput, prop Proposal, day int, slotID int64) FoodFacts {
		for _, p := range prop.Plates {
			if dayOf(p.Date) == dayOf(pwStart)+day && p.SlotID == slotID {
				return in.State.Foods[in.State.proposedDish(p)]
			}
		}
		return FoodFacts{}
	}
	same := func(in ChooseInput, prop Proposal, a, b int64) int {
		n := 0
		for d := range 7 {
			n += b2i(eats(in, prop, d, a).ID == eats(in, prop, d, b).ID)
		}
		return n
	}
	t.Run("a batch feeds different days", func(t *testing.T) {
		in := pwInput(pwLibrary)
		before, _ := pwDayLimit(t, in, 3)
		after, _ := pwDayLimit(t, in, 1)
		assert.Less(t, same(in, after, pwLunch, pwDinner), same(in, before, pwLunch, pwDinner))
	})
	t.Run("another breakfast recipe cooked ahead", func(t *testing.T) {
		in := pwWithSnack(pwInput(pwLibrary))
		in.State.Profile.MinutesWeekday = 90
		for i, name := range []string{"Porridge", "Rice pudding", "Egg muffins", "Banana bread"} {
			f := in.State.Foods[pwOats]
			f.ID, f.Name, f.ReferencePortions, f.Minutes = int64(41+i), name, 4, 10
			in.State.Foods[f.ID] = f
		}
		before, _ := pwDayLimit(t, in, 3)
		after, _ := pwDayLimit(t, in, 1)
		assert.Less(t, same(in, after, pwBreakfast, pwSnack), same(in, before, pwBreakfast, pwSnack))
	})
	t.Run("a breakfast made without heat", func(t *testing.T) {
		in := pwCold(pwWithSnack(pwInput(pwLibrary)), false)
		first := func(limit int) food.Role {
			prop, _ := pwDayLimit(t, in, limit)
			return eats(in, prop, 0, pwBreakfast).Role
		}
		assert.Equal(t, food.RoleMain, first(3), "before: the first breakfast is the day's dish")
		assert.Equal(t, food.RoleStandalone, first(1))
	})
}

// A kept meal counts and stays: the run gives the day's other meals another
// dish where a batch or a cooking time allows one.
func TestHeuristic_DayLimitCountsAKeptMeal(t *testing.T) {
	one := 1.0
	c := pwCell(3, pwDinner)
	in := pwInput(pwLibrary)
	in.State.Plates = []Plate{{ID: 5, Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []Component{{FoodID: 6, Portions: &one}}}}
	prop, _ := pwDayLimit(t, in, 1)
	for _, p := range prop.Plates {
		if dayOf(p.Date) == dayOf(c.Date) {
			assert.NotEqual(t, c.SlotID, p.SlotID)
			assert.NotEqual(t, int64(6), in.State.proposedDish(p))
		}
	}
}

// Any figure that rises is a loss, on one day and by one gram too: another good
// day or a dish less elsewhere never pays for it.
func TestDayCost_HoldsOnlyWithoutALoss(t *testing.T) {
	low := func(code, date string, short float64) Issue {
		rule, open, edge := "S2", "kcal", "band_low_kcal"
		if code == CodeProteinLow {
			rule, open, edge = "S3", "protein_g", "min_g"
		}
		return Issue{Rule: rule, Code: code, Date: date, Params: map[string]any{open: 100.0, edge: 100 + short}}
	}
	cost := func(repeats int) dayCost {
		return dayCost{repeats: repeats, costs: map[[2]string]float64{
			{"variety", ""}: 1, {"cooking_times", ""}: 5, {"meat_fish_legumes", "over"}: 40,
		}, goals: []Issue{low(CodeProteinLow, "2027-01-04", 20), low(CodeKcalBelowBand, "2027-01-05", 60)}}
	}
	base := cost(3)
	assert.False(t, base.holds(base), "as many repeats")
	assert.True(t, cost(1).holds(base))
	for name, tc := range map[string]struct {
		change func(*dayCost)
		why    string
	}{
		"one main repeat more":      {func(c *dayCost) { c.costs[[2]string{"variety", ""}]++ }, "variety"},
		"a new figure":              {func(c *dayCost) { c.costs[[2]string{"kitchen_minutes", "days"}] = 1 }, "kitchen_minutes"},
		"4 g more meat":             {func(c *dayCost) { c.costs[[2]string{"meat_fish_legumes", "over"}] += 4 }, "meat_fish_legumes"},
		"another day short":         {func(c *dayCost) { c.goals[0].Date = "2027-01-06" }, "nutrition_goals"},
		"energy traded for grams":   {func(c *dayCost) { c.goals[1] = low(CodeProteinLow, "2027-01-05", 20) }, "nutrition_goals"},
		"the same day much shorter": {func(c *dayCost) { c.goals[0] = low(CodeProteinLow, "2027-01-04", 30) }, "nutrition_goals"},
	} {
		c := cost(1)
		tc.change(&c)
		assert.False(t, c.holds(base), name)
		assert.Equal(t, []string{tc.why}, c.lost(base), name)
	}
}

// A refused walk with as many repeats as the one taken explains none of them.
func TestWalksLost_OnlyFromWalksWithFewerRepeats(t *testing.T) {
	cost := func(repeats int, why string) dayCost {
		return dayCost{repeats: repeats, costs: map[[2]string]float64{{why, ""}: 1}}
	}
	refused := []dayCost{cost(1, "cooking_times"), cost(2, "kitchen_minutes"), cost(3, "variety")}
	assert.Equal(t, []string{"cooking_times"}, walksLost(dayCost{repeats: 5}, dayCost{repeats: 2}, refused))
	assert.Empty(t, walksLost(dayCost{repeats: 5}, dayCost{repeats: 1}, refused))
}

// The run log names why a day still repeats a dish.
func TestDayRepeats_SaysWhy(t *testing.T) {
	proposed := func(cookLimit, other int) (State, Target) { // other: the day another dish is cooked
		in := pwInput(pwLibrary)
		s := in.State
		s.Settings.MaxDishMealsPerDay, s.Settings.MaxCookOccasionsPerDay = 1, cookLimit
		cook, eat := pwCell(1, pwLunch), pwCell(1, pwDinner)
		prop := Proposal{
			Sessions: []ProposedSession{{Key: "a", FoodID: 6, CookDate: cook.Date, CookSlotID: cook.SlotID, Portions: 2}},
			Plates: []ProposedPlate{
				{Date: cook.Date, SlotID: cook.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 6, Portions: 1, SessionKey: "a"}}},
				{Date: eat.Date, SlotID: eat.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 6, Portions: 1, SessionKey: "a"}}},
			},
		}
		if other >= 0 {
			at := pwCell(other, pwDinner)
			prop.Sessions = append(prop.Sessions, ProposedSession{Key: "b", FoodID: 1, CookDate: at.Date, CookSlotID: at.SlotID, Portions: 2})
			prop.Plates = append(prop.Plates, ProposedPlate{Date: at.Date, SlotID: at.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 1, Portions: 1, SessionKey: "b"}}})
		}
		return Merge(s, in.Target, prop), in.Target
	}
	why := func(s State, t Target, lost []string, dropped bool) []string {
		got := dayRepeats(s, t, lost, dropped)
		if len(got) != 1 {
			return []string{fmt.Sprint(got)}
		}
		return got[0].Why
	}
	s, tgt := proposed(1, 2)
	assert.Equal(t, []string{"no_cooking_time_left"}, why(s, tgt, []string{"cooking_times"}, false))
	assert.Equal(t, []string{"nutrition_goals"}, why(s, tgt, []string{"nutrition_goals"}, true), "the plan with fewer repeats was dropped")
	s, tgt = proposed(2, -1)
	assert.Equal(t, []string{"kitchen_minutes"}, why(s, tgt, []string{"kitchen_minutes"}, false), "the day may cook again")
	assert.Equal(t, []string{"none_better"}, why(s, tgt, nil, false))
	s, tgt = proposed(1, 0)
	assert.Equal(t, []string{"none_better"}, why(s, tgt, nil, false), "yesterday's batch keeps until the meal")

	s, tgt = proposed(1, -1)
	friday := pwCell(-1, pwDinner)
	s.Sessions = append(s.Sessions, Session{CookSession: plate.CookSession{ID: 7, FoodID: 1, CookDate: friday.Date, CookSlotID: friday.SlotID, Portions: 2}})
	assert.Equal(t, []string{"no_cooking_time_left"}, why(s, tgt, nil, false), "last week's batch cooks no more")

	// A snack that eats lunch's dish on a day that may cook no more.
	snack := func(cold bool) []string {
		in := pwWithSnack(pwInput(pwLibrary))
		if cold {
			in = pwCold(in, false)
		}
		in.State.Settings.MaxDishMealsPerDay = 1
		cook, eat := pwCell(1, pwLunch), pwCell(1, pwSnack)
		s := Merge(in.State, in.Target, Proposal{
			Sessions: []ProposedSession{{Key: "a", FoodID: 6, CookDate: cook.Date, CookSlotID: cook.SlotID, Portions: 2}},
			Plates: []ProposedPlate{
				{Date: cook.Date, SlotID: cook.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 6, Portions: 1, SessionKey: "a"}}},
				{Date: eat.Date, SlotID: eat.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: 6, Portions: 1, SessionKey: "a"}}},
			},
		})
		return why(s, in.Target, nil, false)
	}
	assert.Equal(t, []string{"no_cooking_time_left"}, snack(false))
	assert.Equal(t, []string{"none_better"}, snack(true), "muesli needs no cooking time")

	kept := pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 6})
	assert.Equal(t, []string{"kept_meals"}, why(kept, WindowTarget(kept), nil, false))
}
