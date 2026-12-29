package planning

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

const pwMuesli, pwQuark, pwBowl = int64(21), int64(22), int64(23)

// pwCold adds recipes made without heat to the pw library: two for a
// breakfast or snack (the oats too) and, with bowl, one main.
func pwCold(in ChooseInput, bowl bool) ChooseInput {
	cold := func(id int64, name string, role food.Role, kcal float64) {
		in.State.Foods[id] = FoodFacts{
			ID: id, Name: name, Kind: food.KindComposed, Role: role, DietClass: "vegetarian",
			Macros:            nutrition.Macros{Kcal: kcal, Protein: kcal / 20, Fat: kcal / 45, Carbs: kcal / 8, Fiber: 4},
			NutritionComplete: true, ReferencePortions: 1, Minutes: 5, PrepMinutes: 5, PrepKnown: true, NoHeat: true,
		}
	}
	cold(pwMuesli, "Muesli", food.RoleStandalone, 400)
	cold(pwQuark, "Quark with fruit", food.RoleStandalone, 250)
	if bowl {
		cold(pwBowl, "Salad bowl", food.RoleMain, 600)
	}
	f := in.State.Foods[pwOats]
	f.NoHeat, f.PrepMinutes, f.PrepKnown, f.Minutes = true, 5, true, 5
	in.State.Foods[pwOats] = f
	return in
}

// A household that cooks at most once a day without leftovers got no
// breakfast and no snack: every recipe took a cooking time, muesli too. A
// recipe made without heat takes none, so those meals are filled and lunch
// and dinner keep the day's cooking times. With one cooking time the dinner is
// filled by the dish made without heat, when the library has one.
func TestHeuristic_WithoutLeftoversBreakfastAndSnackAreMadeWithoutHeat(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		limit int
		bowl  bool
		empty map[int64]int
	}{
		{"one cooking time", 1, false, map[int64]int{pwDinner: 7}},
		{"one cooking time and a cold main", 1, true, map[int64]int{}}, // the bowl again: a repeat weighs less than an empty meal
		{"two cooking times", 2, false, map[int64]int{}},
		{"three cooking times", 3, false, map[int64]int{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := pwCold(pwWithSnack(pwInput(pwLibrary)), tc.bowl)
			in.State.Settings.BatchCooking = false
			in.State.Settings.MaxCookOccasionsPerDay = tc.limit
			in.State.coldCounts = true // as a generation plans: the fills are free all the same
			prop, ev := pwPlan(t, in)
			assert.Equal(t, tc.empty, pwEmpty(in, prop), "meals left empty, per slot")
			for _, is := range violations(ev.Issues) {
				assert.Equal(t, CodeMissingPlate, is.Code, "no rule breaks but the empty meals: %s %s", is.Code, is.Date)
			}
			for _, d := range ev.Days {
				assert.LessOrEqual(t, d.CookOccasions, tc.limit, "cooking times on %s", d.Date)
			}
			for _, p := range prop.Plates {
				if p.SlotID != pwBreakfast && p.SlotID != pwSnack {
					continue
				}
				require.NotEmpty(t, p.Components)
				assert.True(t, in.State.Foods[p.Components[0].FoodID].NoHeat || tc.limit == 3,
					"%s slot %d holds %s", p.Date.Format("Mon"), p.SlotID, in.State.Foods[p.Components[0].FoodID].Name)
			}
		})
	}
}

// pwWarm adds n breakfast recipes that need heat: the library then has more
// breakfast recipes than a week of breakfasts, most of them out of reach
// without a cooking time.
func pwWarm(in ChooseInput, n int) ChooseInput {
	for i := range int64(n) {
		in.State.Foods[40+i] = FoodFacts{
			ID: 40 + i, Name: "Porridge", Kind: food.KindComposed, Role: food.RoleStandalone, DietClass: "vegetarian",
			Macros:            nutrition.Macros{Kcal: 350, Protein: 15, Fat: 8, Carbs: 50, Fiber: 4},
			NutritionComplete: true, ReferencePortions: 1, Minutes: 10, PrepMinutes: 2, PrepKnown: true,
		}
	}
	return in
}

// The three recipes made without heat come again through the week where the
// finished plan relaxes the variety rule for them: 14 breakfasts and snacks
// are more than the library's breakfast recipes. Seven breakfasts are not:
// there a repeat would break the rule, so only three are filled.
func TestHeuristic_MealsMadeWithoutHeatRepeatOnlyWhereTheVarietyRuleIsRelaxed(t *testing.T) {
	tests := []struct {
		name  string
		snack bool
		empty map[int64]int
	}{
		{"breakfast and snack", true, map[int64]int{pwDinner: 7}},
		{"breakfast only", false, map[int64]int{pwBreakfast: 4, pwDinner: 7}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := pwInput(pwLibrary)
			if tc.snack {
				in = pwWithSnack(in)
			}
			in = pwWarm(pwCold(in, false), 6)
			in.State.Settings.BatchCooking = false
			in.State.Settings.MaxCookOccasionsPerDay = 1
			prop, ev := pwPlan(t, in)
			assert.Equal(t, tc.empty, pwEmpty(in, prop), "meals left empty, per slot")
			for _, is := range violations(ev.Issues) {
				assert.Equal(t, CodeMissingPlate, is.Code, "no rule breaks but the empty meals: %s %s", is.Code, is.Date)
			}
		})
	}
}

// With a main made without heat for every dinner no meal stays empty: the
// breakfasts and snacks take the breakfast recipes again and leave those
// mains to the dinners.
func TestHeuristic_MainsMadeWithoutHeatAreLeftToTheDinners(t *testing.T) {
	in := pwWarm(pwCold(pwWithSnack(pwInput(pwLibrary)), true), 6)
	for i := range int64(6) {
		f := in.State.Foods[pwBowl]
		f.ID, f.Name = 50+i, fmt.Sprintf("Cold plate %d", i+1)
		in.State.Foods[f.ID] = f
	}
	in.State.Settings.BatchCooking = false
	in.State.Settings.MaxCookOccasionsPerDay = 1
	in.State.coldCounts = true
	prop, ev := pwPlan(t, in)
	assert.Empty(t, pwEmpty(in, prop))
	assert.Empty(t, violations(ev.Issues))
	for _, p := range prop.Plates {
		if p.SlotID == pwBreakfast || p.SlotID == pwSnack {
			f := in.State.Foods[p.Components[0].FoodID]
			assert.Equal(t, food.RoleStandalone, f.Role, "%s slot %d holds %s", p.Date.Format("Mon"), p.SlotID, f.Name)
		}
	}
}

// Without such a recipe nothing changes: unknown times are a cooking time.
func TestHeuristic_WithoutLeftoversARecipeWithoutTimesStillNeedsACookingTime(t *testing.T) {
	in := pwWithSnack(pwInput(pwLibrary))
	in.State.Settings.BatchCooking = false
	prop, _ := pwPlan(t, in)
	assert.Equal(t, map[int64]int{pwBreakfast: 7, pwSnack: 7, pwDinner: 7}, pwEmpty(in, prop))
}

// While a plan is generated a cook the proposal adds without heat takes its
// day's cooking time as it did before, so the passes after the walk place
// nothing they could not place before. Only the cook the planner made to fill
// a meal is free. The saved plan counts neither.
func TestIndex_AGenerationCountsACookWithoutHeatItDidNotMakeToFillAMeal(t *testing.T) {
	in := pwCold(pwInput(pwLibrary), false)
	c := in.Target.Cells[0]
	occasions := func(generating, fill bool) int {
		s := in.State
		s.coldCounts = generating
		prop := Proposal{
			Sessions: []ProposedSession{{Key: "s1", FoodID: pwMuesli, CookDate: c.Date, CookSlotID: c.SlotID, Portions: 1, coldFill: fill}},
			Plates:   []ProposedPlate{{Date: c.Date, SlotID: c.SlotID, Components: []ProposedComponent{{FoodID: pwMuesli, Portions: 1, SessionKey: "s1"}}}},
		}
		return len(newIndex(Merge(s, in.Target, prop), in.Target).occasions[dayOf(c.Date)])
	}
	assert.Equal(t, 1, occasions(true, false), "the generation counts it")
	assert.Equal(t, 0, occasions(true, true), "but not the fill of an empty meal")
	assert.Equal(t, 0, occasions(false, false), "and the saved plan counts none")
}

// pwSameCount asserts that the walk's own count of cooking times is the one
// the generation's check reads from its proposal, day by day.
func pwSameCount(t *testing.T, in ChooseInput, h *planner, prop Proposal) {
	t.Helper()
	x := newIndex(Merge(in.State, in.Target, prop), in.Target)
	for _, d := range in.State.Window.Days() {
		assert.Len(t, x.occasions[dayOf(d)], len(h.occasions[dayOf(d)]), "cooking times on %s", d.Format("Mon"))
	}
}

// A breakfast cooked ahead goes beside a cook that has the heat on, never
// beside a meal made without heat to fill a day that may not cook again: there
// it would be a second cooking time of the day, which the walk does not count
// and the generation's check does.
func TestHeuristic_ABreakfastCookedAheadDoesNotJoinAFillMadeWithoutHeat(t *testing.T) {
	in := pwCold(pwInput(pwLibrary), true)
	in.State.coldCounts = true
	h := newPlanner(in)
	lunch, dinner, breakfast := pwCell(0, pwLunch), pwCell(0, pwDinner), pwCell(1, pwBreakfast)
	ok, err := h.cookCold(dinner)
	require.NoError(t, err)
	require.True(t, ok, "the dinner is filled without heat")
	require.NoError(t, h.cook(lunch))
	require.True(t, h.lightAhead(breakfast, 1), "the breakfast is cooked ahead")
	ahead := h.prop.Sessions[len(h.prop.Sessions)-1]
	assert.Equal(t, lunch, plate.CellKey{Date: ahead.CookDate, SlotID: ahead.CookSlotID}, "beside the lunch's cook")
	pwSameCount(t, in, h, h.prop)
	assert.Len(t, newIndex(Merge(in.State, in.Target, h.prop), in.Target).occasions[dayOf(lunch.Date)], 1, "the day cooks once")
}

// The walk and the generation's check count the same cooking times, whatever
// the walk filled without heat.
func TestHeuristic_TheWalkCountsTheCookingTimesTheCheckCounts(t *testing.T) {
	t.Parallel()
	for _, batch := range []bool{true, false} {
		for limit := 1; limit <= 3; limit++ {
			for _, bowl := range []bool{false, true} {
				t.Run(fmt.Sprintf("batch %v limit %d cold main %v", batch, limit, bowl), func(t *testing.T) {
					in := pwCold(pwWithSnack(pwInput(pwLibrary)), bowl)
					in.State.Settings.BatchCooking = batch
					in.State.Settings.MaxCookOccasionsPerDay = limit
					in.State.coldCounts = true
					h, prop, err := planWithForcedCooks(in, newPlanner(in))
					require.NoError(t, err)
					pwSameCount(t, in, h, prop)
				})
			}
		}
	}
}

// Batch cooking stays what it is: oats made without heat are still made once
// for several breakfasts and eaten as leftovers.
func TestHeuristic_ABatchMadeWithoutHeatIsStillMadeOnce(t *testing.T) {
	in := pwInput(pwLibrary)
	f := in.State.Foods[pwOats]
	f.NoHeat, f.PrepMinutes, f.PrepKnown, f.Minutes, f.ReferencePortions = true, 5, true, 5, 3
	in.State.Foods[pwOats] = f
	prop, ev := pwPlan(t, in)
	assert.Empty(t, pwEmpty(in, prop))
	assert.Empty(t, violations(ev.Issues))
	made, eaten := 0, 0
	for _, ss := range prop.Sessions {
		if ss.FoodID == pwOats {
			made++
		}
	}
	for _, p := range prop.Plates {
		for _, c := range p.Components {
			if c.FoodID == pwOats {
				eaten++
				assert.NotEmpty(t, c.SessionKey, "eaten from its batch")
			}
		}
	}
	assert.GreaterOrEqual(t, eaten, 6, "the week's breakfasts")
	assert.Less(t, made, eaten, "a batch feeds several breakfasts")
}
