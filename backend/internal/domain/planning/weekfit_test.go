package planning_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/nutrition"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// Mains of the fit week: 104 and 105 are the fatty ones.
const (
	fatty1 int64 = 104
	fatty2 int64 = 105
	spare1 int64 = 109
	spare2 int64 = 110
)

// fitState is the batch cooker with a fat goal of 25 % and a carb goal of
// 50 % of the energy (ranges 20-30 and 45-55). Every main and the oats sit in
// the middle of both ranges; the mains 104 and 105 hold 45 g of fat a portion.
// A day of two mains and oats is 1550 kcal.
func fitState() planning.State {
	s := batchCooker()
	s.Profile.KcalTarget, s.Profile.FatPct, s.Profile.CarbsPct = f64(1550), f64(25), f64(50)
	for id, f := range s.Foods {
		if f.Macros.Kcal == 600 {
			f.Macros = nutrition.Macros{Kcal: 600, Protein: 30, Fat: 17, Carbs: 75}
		}
		s.Foods[id] = f
	}
	o := s.Foods[oats]
	o.Macros = nutrition.Macros{Kcal: 350, Protein: 17.5, Fat: 10, Carbs: 44}
	s.Foods[oats] = o
	for _, id := range []int64{fatty1, fatty2} {
		f := s.Foods[id]
		f.Macros.Fat, f.Macros.Carbs = 45, 30
		s.Foods[id] = f
	}
	return s
}

// fitPlan cooks five batches for the 14 lunches and dinners of s, one of each
// food, and oats for the breakfasts no routine holds.
func fitPlan(s planning.State, foods [5]int64) planning.Proposal {
	var cells []planning.Cell
	for _, c := range s.Cells {
		if c.SlotID != breakfast {
			cells = append(cells, c)
		}
	}
	var prop planning.Proposal
	for gi, g := range [][]int{{0, 1, 2}, {3, 4, 5}, {6, 7, 8}, {9, 10, 11}, {12, 13}} {
		key := string(rune('a' + gi))
		first := cells[g[0]]
		prop.Sessions = append(prop.Sessions, planning.ProposedSession{Key: key, FoodID: foods[gi], CookDate: first.Date, CookSlotID: first.SlotID, Portions: float64(len(g))})
		for _, ci := range g {
			prop.Plates = append(prop.Plates, planning.ProposedPlate{
				Date: cells[ci].Date, SlotID: cells[ci].SlotID, Eaters: 1,
				Components: []planning.ProposedComponent{{FoodID: foods[gi], Portions: 1, SessionKey: key}},
			})
		}
	}
	for _, c := range s.Cells {
		if c.SlotID == breakfast && !slices.ContainsFunc(s.Plates, func(p planning.Plate) bool { return p.Date.Equal(c.Date) && p.SlotID == breakfast }) {
			prop.Plates = append(prop.Plates, planning.ProposedPlate{Date: c.Date, SlotID: breakfast, Eaters: 1, Components: []planning.ProposedComponent{{FoodID: oats, Portions: 1}}})
		}
	}
	return prop
}

func fatWeek() [5]int64 { return [5]int64{fatty1, fatty2, 106, 107, 108} }

func fitEval(t *testing.T, s planning.State, p planning.Proposal) planning.Evaluation {
	t.Helper()
	ev := planning.Evaluate(planning.Merge(s, windowTarget(s), p), windowTarget(s))
	require.NotNil(t, ev.Week)
	return ev
}

func fitRun(s planning.State, p planning.Proposal) (planning.Proposal, []string) {
	return planning.FitWeek(planning.ChooseInput{State: s, Target: windowTarget(s)}, p)
}

func fitHolds(p planning.Proposal, id int64) int {
	n := 0
	for _, pl := range p.Plates {
		for _, c := range pl.Components {
			if c.FoodID == id {
				n++
			}
		}
	}
	return n
}

// A week above its calorie range comes down into it, and every change is
// named in a note.
func TestFitWeek_BringsAHighWeekDown(t *testing.T) {
	s := fitState()
	s.Profile.KcalTarget = f64(1300)
	prop := fitPlan(s, [5]int64{106, 107, 108, spare1, spare2})
	pol := planning.PolicyOf(s.Profile)
	require.Greater(t, fitEval(t, s, prop).Week.Pct, pol.WeekHigh*100)

	got, notes := fitRun(s, prop)
	after := fitEval(t, s, got)
	assert.LessOrEqual(t, after.Week.Pct, pol.WeekHigh*100+1e-9)
	assert.GreaterOrEqual(t, after.Week.Pct, pol.WeekLow*100-1e-9)
	assert.NotEmpty(t, notes)
	for _, n := range notes {
		assert.Contains(t, n, "Week goals: ")
	}
	assert.Len(t, violations(after.Issues), len(violations(fitEval(t, s, prop).Issues)), "no hard issue is added")
}

// Fat above and carbs under their ranges come into them, on the cooking
// times the plan had.
func TestFitWeek_BringsTheSharesIntoRange(t *testing.T) {
	s := fitState()
	prop := fitPlan(s, fatWeek())
	pol := planning.PolicyOf(s.Profile)
	before := fitEval(t, s, prop)
	require.Greater(t, before.Week.FatPct, pol.FatHigh)
	require.Less(t, before.Week.CarbsPct, pol.CarbsLow)

	got, notes := fitRun(s, prop)
	after := fitEval(t, s, got)
	assert.LessOrEqual(t, after.Week.FatPct, pol.FatHigh+1e-9, "%v", notes)
	assert.GreaterOrEqual(t, after.Week.CarbsPct, pol.CarbsLow-1e-9, "%v", notes)
	assert.InDelta(t, 100, after.Week.Pct, 5)
	assert.LessOrEqual(t, len(got.Sessions), len(prop.Sessions), "no cook is added")
	assert.LessOrEqual(t, cookDaysOf(s, got), cookDaysOf(s, prop), "no cooking day is added")
	assert.Len(t, violations(after.Issues), len(violations(fitEval(t, s, prop).Issues)), "no hard issue is added")
}

// The only dishes that would fix the fat hold a third of the protein: with a
// protein goal the week just meets, they stay out and the protein stays met.
func TestFitWeek_RefusesToPayWithProtein(t *testing.T) {
	s := fitState()
	for _, id := range []int64{spare1, spare2} {
		f := s.Foods[id]
		f.Macros.Protein = 10
		s.Foods[id] = f
	}
	prop := fitPlan(s, fatWeek())

	free, _ := fitRun(s, prop)
	require.Positive(t, fitHolds(free, spare1)+fitHolds(free, spare2), "without a protein goal the lean dishes come in")

	s.Profile.WeightKg, s.Profile.ProteinGPerKg = f64(77), f64(1)
	require.GreaterOrEqual(t, fitEval(t, s, prop).Week.ProteinPct, 100.0)
	got, notes := fitRun(s, prop)
	assert.Zero(t, fitHolds(got, spare1)+fitHolds(got, spare2), "%v", notes)
	assert.GreaterOrEqual(t, fitEval(t, s, got).Week.ProteinPct, 100.0-1e-9, "%v", notes)
}

// A leaner dish cooked fresh for one leftover meal would help the fat, but it
// is one more cooking time on that day: refused. The same dish on the batch's
// own cooking time is kept.
func TestFitWeek_RefusesAnotherCookingTime(t *testing.T) {
	s := fitState()
	s.Settings.MaxCookOccasionsPerDay = 2 // the day's cap is not what refuses
	prop := fitPlan(s, fatWeek())
	before := fitEval(t, s, prop)

	fresh := fitPlan(s, fatWeek())
	fresh.Sessions[0].Portions-- // Sat dinner leaves the batch cooked at lunch
	fresh.Plates[1].Components = []planning.ProposedComponent{{FoodID: spare1, Portions: 1}}
	after := fitEval(t, s, fresh)
	require.Less(t, after.Week.FatPct, before.Week.FatPct)
	assert.False(t, planning.FitKeeps(s, before, after))

	swapped := fitPlan(s, [5]int64{spare1, fatty2, 106, 107, 108})
	assert.True(t, planning.FitKeeps(s, before, fitEval(t, s, swapped)))
}

// The week's new dish stays although it is the fatty one, and a plate the run
// only adds to is not touched.
func TestFitWeek_LeavesNewDishesAndKeptPlatesAlone(t *testing.T) {
	s := fitState()
	f := s.Foods[fatty1]
	f.ExploreTag, f.LastEaten = true, nil
	s.Foods[fatty1] = f
	require.True(t, s.Foods[fatty1].Explore())
	prop := fitPlan(s, fatWeek())
	kept := s.Plates[0] // a routine breakfast
	added := planning.ProposedPlate{PlateID: kept.ID, Date: kept.Date, SlotID: kept.SlotID, Components: []planning.ProposedComponent{{FoodID: 201, Portions: 1}}}
	prop.Plates = append(prop.Plates, added)

	got, notes := fitRun(s, prop)
	require.NotEmpty(t, notes, "the pass did change the week")
	assert.Equal(t, 3, fitHolds(got, fatty1), "%v", notes)
	assert.Zero(t, fitHolds(got, fatty2), "the older fatty dish is the one replaced: %v", notes)
	assert.Contains(t, got.Plates, added)
}

// The mains cannot reach the protein target inside the calories: the fit takes
// a quarter portion off and puts a protein food in its place, and the week's
// protein comes closer to its target inside the calorie range.
func TestFitWeek_MakesRoomForProtein(t *testing.T) {
	t.Parallel()
	s := fitState()
	s.Profile.WeightKg, s.Profile.ProteinGPerKg = f64(100), f64(1)
	s.Foods[skyr] = planning.FoodFacts{
		ID: skyr, Name: "Skyr", Kind: food.KindLeaf, DietClass: diet.Vegetarian, NoCook: true, NutritionComplete: true,
		Macros: nutrition.Macros{Kcal: 60, Protein: 11, Fat: 0.2, Carbs: 4},
	}
	s.NoCook = append(s.NoCook, skyr)
	prop := fitPlan(s, [5]int64{106, 107, 108, spare1, spare2})
	before := fitEval(t, s, prop)
	require.Less(t, before.Week.ProteinPct, 100.0)

	got, notes := fitRun(s, prop)
	after := fitEval(t, s, got)
	pol := planning.PolicyOf(s.Profile)
	assert.Positive(t, fitHolds(got, skyr), "%v", notes)
	assert.True(t, slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, `"Skyr" added`) }), "%v", notes)
	assert.Greater(t, after.Week.ProteinPct, before.Week.ProteinPct)
	assert.LessOrEqual(t, after.Week.Pct, pol.WeekHigh*100+1e-9)
	assert.GreaterOrEqual(t, after.Week.Pct, pol.WeekLow*100-1e-9)
	assert.Len(t, violations(after.Issues), len(violations(before.Issues)), "no hard issue is added")

	again, againNotes := fitRun(s, prop)
	assert.Equal(t, got, again)
	assert.Equal(t, notes, againNotes)

	// The protein food never comes beside a recipe that holds it already, also
	// one that is no lunch or dinner main (S9 judges that plate only once it
	// is saved).
	beside := func(p planning.Proposal, id int64) (n int) {
		for _, pl := range p.Plates {
			has := func(want int64) bool {
				return slices.ContainsFunc(pl.Components, func(c planning.ProposedComponent) bool { return c.FoodID == want })
			}
			if has(skyr) && has(id) {
				n++
			}
		}
		return n
	}
	require.Positive(t, beside(got, 106), "%v", notes)
	f := s.Foods[106]
	f.Role, f.Leaves = food.RoleStandalone, map[int64]float64{skyr: 50}
	s.Foods[106] = f
	held, heldNotes := fitRun(s, prop)
	assert.Positive(t, fitHolds(held, skyr), "%v", heldNotes)
	assert.Zero(t, beside(held, 106), "%v", heldNotes)
}

// proteinLeaves adds n no-cook protein foods of kcal per 100 g to s (ids from
// 920).
func proteinLeaves(s *planning.State, n int, kcal float64) {
	for i := range n {
		id := int64(920 + i)
		s.Foods[id] = planning.FoodFacts{
			ID: id, Name: fmt.Sprintf("Curd %d", i+1), Kind: food.KindLeaf, DietClass: diet.Vegetarian, NoCook: true, NutritionComplete: true,
			Macros: nutrition.Macros{Kcal: kcal + float64(i), Protein: 11, Fat: 0.2, Carbs: 4},
		}
		s.NoCook = append(s.NoCook, id)
	}
}

// The fit's budget counts every evaluation, also those the search for a
// protein food runs: with a protein target out of reach and a large no-cook
// library the pass still ends inside maxFitTrials (4,772 runs of the check
// when the search is not counted). Not parallel: it reads the process's count.
func TestFitWeek_StaysInsideItsBudget(t *testing.T) {
	s := fitState()
	s.Profile.WeightKg, s.Profile.ProteinGPerKg = f64(100), f64(2.5)
	proteinLeaves(&s, 200, 250)
	prop := fitPlan(s, [5]int64{106, 107, 108, spare1, spare2})

	before := planning.Checks()
	_, notes := fitRun(s, prop)
	spent := planning.Checks() - before
	require.NotEmpty(t, notes)
	// One more for the evaluation the pass starts from.
	assert.LessOrEqual(t, spent, int64(planning.MaxFitTrials)+1)
	assert.Greater(t, spent, int64(planning.MaxFitTrials)/2, "the case does press on the budget")
}

// A day that already has its protein add gets no second one from the fit.
func TestFitWeek_KeepsTheDaysProteinAddCap(t *testing.T) {
	s := fitState()
	s.Profile.WeightKg, s.Profile.ProteinGPerKg = f64(100), f64(1)
	proteinLeaves(&s, 3, 60)
	adds := func(p planning.Proposal) map[string]int {
		out := map[string]int{}
		for _, pl := range p.Plates {
			for _, c := range pl.Components {
				if c.FoodID >= 920 {
					out[pl.Date.Format(time.DateOnly)]++
				}
			}
		}
		return out
	}
	prop := fitPlan(s, [5]int64{106, 107, 108, spare1, spare2})
	free, _ := fitRun(s, prop)
	require.NotEmpty(t, adds(free), "without an add of its own the day gets one")

	for pi, pl := range prop.Plates {
		if pl.SlotID == dinner {
			prop.Plates[pi].Components = append(prop.Plates[pi].Components, planning.ProposedComponent{FoodID: 920, Grams: 100})
		}
	}
	got, notes := fitRun(s, prop)
	assert.Equal(t, adds(prop), adds(got), "%v", notes)
}

// A week under its calorie range grows, but not the meal that was asked to be
// light.
func TestFitWeek_NeverGrowsALightMeal(t *testing.T) {
	s := fitState()
	s.SlotNames = map[int64]string{breakfast: "slot.breakfast", lunch: "slot.lunch", dinner: "slot.dinner"}
	s.Profile.KcalTarget = f64(1900)
	prop := fitPlan(s, [5]int64{106, 107, 108, spare1, spare2})
	prop.Light = []planning.LightIntent{{Date: mon, Scope: "meal", Slot: "dinner"}}
	for pi, pl := range prop.Plates {
		if pl.Date.Format(time.DateOnly) == mon && pl.SlotID == dinner {
			// Under its cap: only a side, the batch feeds one meal less.
			prop.Plates[pi].Components = []planning.ProposedComponent{{FoodID: 201, Portions: 1}}
			prop.Sessions[1].Portions--
		}
	}
	lightKcal := func(p planning.Proposal) (kcal float64) {
		for _, pl := range p.Plates {
			if pl.Date.Format(time.DateOnly) == mon && pl.SlotID == dinner {
				for _, c := range pl.Components {
					kcal += s.Foods[c.FoodID].Macros.Kcal * (c.Portions + c.Grams/100)
				}
			}
		}
		return kcal
	}
	require.Positive(t, lightKcal(prop))

	got, notes := fitRun(s, prop)
	require.NotEmpty(t, notes, "the pass did change the week")
	assert.Greater(t, fitEval(t, s, got).Week.Pct, fitEval(t, s, prop).Week.Pct)
	assert.LessOrEqual(t, lightKcal(got), lightKcal(prop)+1e-9, "%v", notes)
}

// A week inside every band is returned as it came.
func TestFitWeek_ChangesNothingInsideTheBands(t *testing.T) {
	s := fitState()
	prop := fitPlan(s, [5]int64{106, 107, 108, spare1, spare2})
	got, notes := fitRun(s, prop)
	assert.Equal(t, prop, got)
	assert.Empty(t, notes)
}

// The same input gives the same plan and the same notes.
func TestFitWeek_IsDeterministic(t *testing.T) {
	s := fitState()
	prop := fitPlan(s, fatWeek())
	a, an := fitRun(s, prop)
	b, bn := fitRun(s, prop)
	assert.Equal(t, a, b)
	assert.Equal(t, an, bn)
	assert.NotEqual(t, prop, a)
}

// A new dish of the week stays as it was placed: its main keeps its portions
// and its batch, its side stays on the plate at its portion, although both
// are what makes the week fatty.
func TestFitWeek_KeepsANewDishAsPlaced(t *testing.T) {
	const newSide int64 = 202
	s := fitState()
	for _, id := range []int64{fatty1, newSide} {
		f := s.Foods[id]
		f.ExploreTag, f.LastEaten = true, nil
		if id == newSide {
			f.Macros = nutrition.Macros{Kcal: 150, Protein: 2, Fat: 15, Carbs: 2}
		}
		s.Foods[id] = f
		require.True(t, s.Foods[id].Explore())
	}
	prop := fitPlan(s, [5]int64{fatty1, 106, 107, 108, spare1})
	for _, pi := range []int{3, 6, 9} { // the new side beside three other mains
		prop.Plates[pi].Components = append(prop.Plates[pi].Components, planning.ProposedComponent{FoodID: newSide, Portions: 1})
	}
	pol := planning.PolicyOf(s.Profile)
	require.Greater(t, fitEval(t, s, prop).Week.FatPct, pol.FatHigh)

	got, notes := fitRun(s, prop)
	require.NotEmpty(t, notes, "the pass did change the week")
	newParts := func(p planning.Proposal) map[string][]planning.ProposedComponent {
		out := map[string][]planning.ProposedComponent{}
		for _, pl := range p.Plates {
			for _, c := range pl.Components {
				if c.FoodID == fatty1 || c.FoodID == newSide {
					k := fmt.Sprintf("%s/%d", pl.Date.Format(time.DateOnly), pl.SlotID)
					out[k] = append(out[k], c)
				}
			}
		}
		return out
	}
	assert.Equal(t, newParts(prop), newParts(got), "%v", notes)
	assert.Equal(t, prop.Sessions[0], got.Sessions[0], "the new dish's batch: %v", notes)
}

// A dish the run may not hold (Exclude) or was asked to avoid (Avoid) is never
// placed, although it is what would fix the week.
func TestFitWeek_PlacesNoExcludedOrAvoidedDish(t *testing.T) {
	s := fitState()
	prop := fitPlan(s, fatWeek())
	free, _ := fitRun(s, prop)
	require.Positive(t, fitHolds(free, spare1)+fitHolds(free, spare2), "without the lists the spare dishes come in")

	got, notes := planning.FitWeek(planning.ChooseInput{State: s, Target: windowTarget(s), Exclude: []int64{spare1}, Avoid: []int64{spare2}}, prop)
	assert.Zero(t, fitHolds(got, spare1)+fitHolds(got, spare2), "%v", notes)
}

// A leaner dish that was eaten three days ago would fix the fat: it repeats
// the weeks before (H8), so the change is refused.
func TestFitWeek_RefusesAVarietyRepeat(t *testing.T) {
	s := fitState()
	before := fitEval(t, s, fitPlan(s, fatWeek()))
	after := fitEval(t, s, fitPlan(s, [5]int64{101, fatty2, 106, 107, 108}))
	require.Less(t, after.Week.FatPct, before.Week.FatPct)
	assert.False(t, planning.FitKeeps(s, before, after))
}

// A leaner dish the week already eats three times would fix the fat: three
// more meals take it past the dish cap (S8), so the change is refused. With
// room under the cap it is kept.
func TestFitWeek_RefusesADishPastItsCap(t *testing.T) {
	s := fitState()
	s.Settings.VarietyWeeks = 0 // the variety rule is not what refuses
	s.Settings.MaxDishMealsPerWeek = 3
	before := fitEval(t, s, fitPlan(s, fatWeek()))
	twice := fitPlan(s, [5]int64{106, fatty2, 106, 107, 108})
	after := fitEval(t, s, twice)
	require.Less(t, after.Week.FatPct, before.Week.FatPct)
	assert.False(t, planning.FitKeeps(s, before, after))

	s.Settings.MaxDishMealsPerWeek = 6
	assert.True(t, planning.FitKeeps(s, fitEval(t, s, fitPlan(s, fatWeek())), fitEval(t, s, twice)))
}
