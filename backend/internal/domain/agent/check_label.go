package agent

import (
	"slices"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/gates"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// labelNote stands beside every check_label outside find_foods, whose
// description says it, and nowhere else: without an open ingredient the prompt
// and the results are what they were.
const labelNote = "check_label names the ingredients that may hold an allergen the household lists; only the product label tells. When you offer, plan or are asked about such a dish, also after a change, say once to check the label of that ingredient for the allergen. Never call the dish free of it or safe; no check_label is no proof either."

// labelOut is an ingredient of a food for which only the label can tell
// whether it holds the allergens (food.LeafName.OpenAllergens).
type labelOut struct {
	Name      string   `json:"name"`
	Allergens []string `json:"allergens"`
}

// labelsOf lists those of ings for the allergens the household lists, so the
// model does not take silence for "free of".
func labelsOf(ings []food.LeafName, listed []string) []labelOut {
	var out []labelOut
	for _, in := range ings {
		if open := in.OpenAllergens(listed); len(open) > 0 {
			out = append(out, labelOut{Name: food.Data(in.Name), Allergens: open})
		}
	}
	return out
}

// dishLabels is a dish of the plan with an ingredient whose label tells.
type dishLabels struct {
	FoodID      int64      `json:"food_id"`
	Name        string     `json:"name"`
	Ingredients []labelOut `json:"ingredients"`
}

// planLabels lists such dishes among the foods ids of the plan, each once.
func planLabels(st planning.State, ids []int64) []dishLabels {
	listed := gates.HouseholdAllergens(st.Profile.Restrictions)
	var out []dishLabels
	for _, id := range ids {
		if slices.ContainsFunc(out, func(d dishLabels) bool { return d.FoodID == id }) {
			continue
		}
		f := st.Foods[id]
		if l := labelsOf(f.Named, listed); len(l) > 0 {
			out = append(out, dishLabels{FoodID: id, Name: food.Data(f.Name), Ingredients: l})
		}
	}
	return out
}

// altLabels are the ingredients to check of the foods an alternative puts on
// the plate: the dish and a side swapped along with it.
func altLabels(st planning.State, a planning.Alternative) []labelOut {
	var ings []food.LeafName
	for _, op := range a.Ops {
		for _, in := range st.Foods[op.FoodID].Named {
			if !slices.ContainsFunc(ings, func(l food.LeafName) bool { return l.ID == in.ID }) {
				ings = append(ings, in)
			}
		}
	}
	return labelsOf(ings, gates.HouseholdAllergens(st.Profile.Restrictions))
}
