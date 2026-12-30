package planning_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// leaf stores a leaf food.
func (e *svcEnv) leaf(name string) int64 {
	e.t.Helper()
	return e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 120, 7, 2, 18)`, name)
}

// add puts 50 g of a food into recipes.
func (e *svcEnv) add(food int64, recipes ...int64) {
	e.t.Helper()
	for _, id := range recipes {
		e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 50, 'g', 50)`, id, food)
	}
}

// planned are the foods on the window's plates.
func (e *svcEnv) planned() []int64 {
	var out []int64
	for _, p := range e.window() {
		for _, c := range p.Components {
			out = append(out, c.FoodID)
		}
	}
	return out
}

// An ingredient the classifier does not know leaves a recipe's class open
// upwards only: what its known ingredients break of the diet is broken (H5
// diet_incompatible). Before, one unknown ingredient made it a warning. A
// class set by hand, on the recipe or an ingredient, wins.
func TestCheck_H5AnUnknownIngredientHidesNoKnownBreak(t *testing.T) {
	testhelper.Slow(t, "builds a household per case; one goroutine, nothing for -race to find")
	const zorbel = "Zorbel" // on no keyword list
	for _, c := range []struct {
		name, dietType string
		leaves         []string
		user           map[string]string // class set by hand, "" is the recipe
		nested         bool              // the ingredients are a recipe inside the recipe
		want, class    string
	}{
		{name: "meat for vegetarians", dietType: "vegetarian", leaves: []string{"Schweineschnitzel", zorbel}, want: planning.CodeDietIncompatible, class: "omnivore"},
		{name: "meat for pescetarians", dietType: "pescetarian", leaves: []string{zorbel, "Schweineschnitzel"}, want: planning.CodeDietIncompatible, class: "omnivore"},
		{name: "fish for vegetarians", dietType: "vegetarian", leaves: []string{"Lachs", "Gouda", zorbel}, want: planning.CodeDietIncompatible, class: "pescetarian"},
		{name: "cheese for vegans", dietType: "vegan", leaves: []string{"Gouda", zorbel}, want: planning.CodeDietIncompatible, class: "vegetarian"},
		{name: "cheese for vegans in a recipe of the recipe", dietType: "vegan", leaves: []string{"Gouda", zorbel}, nested: true, want: planning.CodeDietIncompatible, class: "vegetarian"},
		{name: "cheese for vegetarians", dietType: "vegetarian", leaves: []string{"Gouda", zorbel}, want: planning.CodeDietUnknown},
		{name: "fish for pescetarians", dietType: "pescetarian", leaves: []string{"Lachs", zorbel}, want: planning.CodeDietUnknown},
		{name: "plants for vegans", dietType: "vegan", leaves: []string{"Linsen", zorbel}, want: planning.CodeDietUnknown},
		{name: "cheese for omnivores", dietType: "omnivore", leaves: []string{"Gouda", zorbel}, want: planning.CodeDietUnknown},
		{name: "meat for omnivores", dietType: "omnivore", leaves: []string{"Schweineschnitzel", zorbel}},
		{name: "recipe set by hand", dietType: "vegetarian", leaves: []string{"Schweineschnitzel", zorbel}, user: map[string]string{"": "vegetarian"}},
		{name: "ingredient set by hand", dietType: "vegetarian", leaves: []string{"Schweineschnitzel", zorbel}, user: map[string]string{"Schweineschnitzel": "vegan"}, want: planning.CodeDietUnknown},
		{name: "unknown ingredient set by hand", dietType: "vegetarian", leaves: []string{"Linsen", zorbel}, user: map[string]string{zorbel: "omnivore"}, want: planning.CodeDietIncompatible, class: "omnivore"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSvcEnv(t)
			e.exec(`UPDATE user_profile SET diet_type = ? WHERE id = 1`, c.dietType)
			dish := e.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Dish', 'composed', 'main', 4)`)
			into := dish
			if c.nested {
				into = e.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Inner', 'composed', 'side_veg', 4)`)
				e.add(into, dish)
			}
			for _, name := range c.leaves {
				id := e.leaf(name)
				e.add(id, into)
				if class := c.user[name]; class != "" {
					e.exec(`UPDATE foods SET diet_class = ? WHERE id = ?`, class, id)
				}
			}
			if class := c.user[""]; class != "" {
				e.exec(`UPDATE foods SET diet_class = ? WHERE id = ?`, class, dish)
			}
			e.userPlate(mon, e.dinner, dish)
			s := e.weekState(0)
			got := only(planning.Check(s, planning.WindowTarget(s)), "H5")
			if c.want == "" {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, c.want, got[0].Code)
			if c.class == "" {
				assert.Equal(t, planning.SeverityWarning, got[0].Severity)
				return
			}
			assert.Equal(t, planning.SeverityViolation, got[0].Severity)
			assert.Equal(t, c.class, got[0].Params["diet_class"], "the reason names what it holds")
		})
	}
}

// Neither chooser plans a main or side whose known ingredients break the diet:
// for vegetarians every beef main holds an ingredient of unknown class, for
// vegans three chickpea mains hold cheese and one, and Side 1 the same.
func TestService_AKnownDietBreakBesideAnUnknownIngredientIsNeverPlanned(t *testing.T) {
	for dietType, setUp := range map[string]func(e *svcEnv) (barred []int64){
		"vegetarian": func(e *svcEnv) []int64 {
			beef := []int64{e.mains[0], e.mains[2], e.mains[4], e.mains[6], e.mains[8]}
			zorbel := e.leaf("Zorbel")
			e.add(zorbel, beef...)
			// A side with ham and an unknown ingredient is no side either.
			e.add(zorbel, e.sides[0])
			e.add(e.leaf("Kochschinken"), e.sides[0])
			return append(beef, e.sides[0])
		},
		"vegan": func(e *svcEnv) []int64 {
			cheesy := []int64{e.mains[3], e.mains[5], e.mains[9]}
			cheesy = append(cheesy, e.sides[0])
			e.add(e.leaf("Zorbel"), cheesy...)
			e.add(e.leaf("Mozzarella"), cheesy...)
			return cheesy
		},
	} {
		t.Run(dietType, func(t *testing.T) {
			e := newLLMEnv(t)
			barred := setUp(e.svcEnv)
			e.exec(`UPDATE user_profile SET diet_type = ? WHERE id = 1`, dietType)
			require.Equal(t, "ok", e.run(e.svcEnv.generate(e.svcEnv.req())).Status)
			for _, id := range e.planned() {
				assert.NotContains(t, barred, id)
			}
			s := e.weekState(0)
			assert.Empty(t, only(planning.Check(s, planning.WindowTarget(s)), "H5"))

			e.gen(submit(t, "tu_1", e.validPlan()))
			reqs := e.client.Requests()
			require.NotEmpty(t, reqs)
			require.Contains(t, reqs[0].System, "|Main 08|")
			for _, id := range barred {
				assert.False(t, strings.Contains(reqs[0].System, "|"+string(s.Foods[id].Name)+"|"), "%s is no candidate of the model", s.Foods[id].Name)
			}
		})
	}
}

// A batch of cheese and an ingredient of unknown class, cooked before the
// household turned vegan, feeds no meal of the week, and the note says why.
func TestService_AnOldBatchOfAKnownDietBreakFeedsNoMeal(t *testing.T) {
	e := newSvcEnv(t)
	e.add(e.leaf("Zorbel"), e.mains[3])
	e.add(e.leaf("Mozzarella"), e.mains[3])
	batch := e.cookedYesterday(e.mains[3])
	e.exec(`UPDATE user_profile SET diet_type = 'vegan' WHERE id = 1`)
	end := e.ok(e.generate(e.req()))
	assert.Empty(t, e.mealsOf(batch))
	assert.Contains(t, end.Notes, "The rest of Main 04 is not planned: it does not suit your diet.")
}

// A dish with meat counts a meat day whatever else is in it.
func TestService_MeatBesideAnUnknownIngredientIsAMeatDay(t *testing.T) {
	e := newSvcEnv(t)
	e.add(e.leaf("Zorbel"), e.mains[4], e.mains[6])
	e.exec(`UPDATE user_profile SET meat_days_per_week_max = 1 WHERE id = 1`)
	e.userPlate(mon, e.dinner, e.mains[4])
	e.userPlate(wed, e.dinner, e.mains[6])
	s := e.weekState(0)
	assert.Equal(t, diet.Omnivore, s.Foods[e.mains[4]].DietClass)
	got := only(planning.Check(s, planning.WindowTarget(s)), "H5")
	require.Len(t, got, 1)
	assert.Equal(t, planning.CodeMeatDaysExceeded, got[0].Code)
}

// The alternatives of a vegetarian's meal list such a dish among the blocked
// ones with its reason; before, it was in neither list.
func TestService_AlternativesBlockAKnownDietBreakBesideAnUnknownIngredient(t *testing.T) {
	e := newSvcEnv(t)
	zorbel := e.leaf("Zorbel")
	e.add(zorbel, e.mains[4], e.mains[5], e.sides[0])
	e.add(e.leaf("Kochschinken"), e.sides[0])
	e.exec(`UPDATE user_profile SET diet_type = 'vegetarian' WHERE id = 1`)
	p := e.userPlate(mon, e.dinner, e.mains[7])
	res, err := e.svc.Alternatives(e.ctx, e.start, day(svcToday), planning.AltRequest{PlateID: p.ID, What: planning.AltMain, Limit: 20, Blocked: true, Pinned: true})
	require.NoError(t, err)
	a := blockedBy(t, res.Blocked, e.mains[4])
	require.NotEmpty(t, a.Breaks)
	assert.True(t, slices.ContainsFunc(a.Breaks, func(is planning.Issue) bool { return is.Code == planning.CodeDietIncompatible }))
	assert.NotContains(t, append(altIDs(res.Alternatives), altIDs(res.Blocked)...), e.mains[5], "a class nobody knows breaks no rule and is no choice")

	res, err = e.svc.Alternatives(e.ctx, e.start, day(svcToday), planning.AltRequest{PlateID: p.ID, What: planning.AltAdd, Limit: 20, Blocked: true, Pinned: true})
	require.NoError(t, err)
	side := blockedBy(t, res.Blocked, e.sides[0])
	assert.True(t, slices.ContainsFunc(side.Breaks, func(is planning.Issue) bool { return is.Code == planning.CodeDietIncompatible }))
	assert.NotContains(t, altIDs(res.Alternatives), e.sides[0])
}
