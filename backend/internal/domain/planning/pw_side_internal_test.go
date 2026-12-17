package planning

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// pwPlan is the heuristic's saved plan of in: Choose and the finishing passes.
func pwPlan(t *testing.T, in ChooseInput) (Proposal, Evaluation) {
	t.Helper()
	prop, err := Heuristic{}.Choose(context.Background(), in)
	require.NoError(t, err)
	prop, _ = finishProposal(in, prop)
	return prop, Evaluate(Merge(in.State, in.Target, prop), in.Target)
}

func pwSides(in ChooseInput, prop Proposal) map[int64][]float64 {
	out := map[int64][]float64{}
	for _, p := range prop.Plates {
		for _, c := range p.Components {
			if in.State.Foods[c.FoodID].Role == food.RoleSideVeg {
				out[p.SlotID] = append(out[p.SlotID], c.Portions)
			}
		}
	}
	return out
}

// A side the plate has no room for is not attached: Greek salad (355 kcal)
// on every plate took a week of 1515 kcal a day to 159 % of it.
func TestHeuristic_SideNeverTakesAPlateOverItsShare(t *testing.T) {
	in := pwInput(pwLibrary, pwCell(1, pwLunch), pwCell(3, pwDinner), pwCell(5, pwLunch))
	prop, ev := pwPlan(t, in)
	require.NotNil(t, ev.Week)
	assert.LessOrEqual(t, ev.Week.Pct, 110.0, "the week stays near its energy target")
	for _, is := range ev.Issues {
		assert.NotEqual(t, CodeKcalBelowBand, is.Code, "no day falls below its band: %v", is.Date)
	}
	for _, p := range prop.Plates {
		if f := in.State.Foods[p.Components[0].FoodID]; f.Macros.Kcal > 600 {
			for _, c := range p.Components[1:] {
				assert.NotEqual(t, pwSalad, c.FoodID, "%s is over the share of its meal: no salad on top", f.Name)
			}
		}
	}
}

// A side that does not fit whole comes as a smaller portion before the plate
// goes without one: 400 kcal plus 355 is over the lunch share (680 x 1.1), 400
// plus three quarters of it is not.
func TestHeuristic_SideComesSmallerBeforeItIsLeftOut(t *testing.T) {
	lib := []pwRecipe{
		{1, "Pan", food.RoleMain, 4, 400, "vegan"},
		{2, "Stew", food.RoleMain, 4, 410, "vegan"},
		{3, "Bake", food.RoleMain, 4, 420, "vegan"},
		{4, "Curry", food.RoleMain, 4, 430, "vegan"},
		{pwSalad, "Greek salad", food.RoleSideVeg, 4, 355, "vegan"},
	}
	in := pwInput(lib)
	prop, _ := pwPlan(t, in)
	sides := pwSides(in, prop)
	require.NotEmpty(t, sides[pwLunch], "lunch plates keep a side")
	for _, portions := range sides {
		for _, p := range portions {
			assert.Less(t, p, 1.0, "the salad is a smaller portion")
			assert.GreaterOrEqual(t, p, 0.5)
		}
	}
	m := Merge(in.State, in.Target, prop)
	assert.Empty(t, violations(Check(m, in.Target)), "the side batch covers what the plates eat")
}

// A library of light mains still gets its sides whole.
func TestHeuristic_LightLibraryKeepsItsSides(t *testing.T) {
	lib := []pwRecipe{
		{1, "Pan", food.RoleMain, 4, 300, "vegan"},
		{2, "Stew", food.RoleMain, 4, 310, "vegan"},
		{3, "Bake", food.RoleMain, 4, 320, "vegan"},
		{4, "Curry", food.RoleMain, 4, 330, "vegan"},
		{pwSalad, "Greek salad", food.RoleSideVeg, 4, 150, "vegan"},
	}
	in := pwInput(lib)
	prop, _ := pwPlan(t, in)
	sides := pwSides(in, prop)
	require.NotEmpty(t, sides[pwLunch])
	require.NotEmpty(t, sides[pwDinner])
	for _, ps := range sides {
		for _, p := range ps {
			assert.GreaterOrEqual(t, p, 1.0, "never a smaller portion")
		}
	}
}

func violations(is []Issue) []Issue {
	var out []Issue
	for _, i := range is {
		if i.Severity == SeverityViolation {
			out = append(out, i)
		}
	}
	return out
}
