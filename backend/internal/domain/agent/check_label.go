package agent

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"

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

// opLabels are the ingredients to check of the foods a change puts on the plan:
// a dish, and a side swapped or added along with it.
func opLabels(st planning.State, ops []planning.OptionOp) []labelOut {
	var ings []food.LeafName
	for _, op := range ops {
		for _, in := range st.Foods[op.FoodID].Named {
			if !slices.ContainsFunc(ings, func(l food.LeafName) bool { return l.ID == in.ID }) {
				ings = append(ings, in)
			}
		}
	}
	return labelsOf(ings, gates.HouseholdAllergens(st.Profile.Restrictions))
}

// labelledWay is a way of find_ways with the ingredients to check of what it
// and its fix put on the plan.
type labelledWay struct {
	planning.Way
	CheckLabel []labelOut `json:"check_label,omitempty"`
}

// labelledWays gives ways their labels to check; any reports that one has some.
func labelledWays(st planning.State, ways []planning.Way) (out []labelledWay, any bool) {
	out = make([]labelledWay, len(ways))
	for i, w := range ways {
		ops := w.Ops
		if w.Fix != nil {
			ops = slices.Concat(ops, w.Fix.Ops)
		}
		out[i] = labelledWay{w, opLabels(st, ops)}
		any = any || len(out[i].CheckLabel) > 0
	}
	return out, any
}

// openNames are the names of the ingredients to check of the plan's foods.
func openNames(st planning.State) (names []string) {
	for _, d := range planLabels(st, slices.Sorted(maps.Keys(st.Foods))) {
		for _, in := range d.Ingredients {
			names = append(names, in.Name)
		}
	}
	return names
}

// openNamesIn are the names the check_label lists of a tool result hold: of
// ingredients (labelOut) or of dishes with them (dishLabels).
func openNamesIn(result json.RawMessage) (names []string) {
	var v any
	if !strings.Contains(string(result), `"check_label"`) || json.Unmarshal(result, &v) != nil {
		return nil
	}
	var walk func(v any, listed bool)
	walk = func(v any, listed bool) {
		switch x := v.(type) {
		case map[string]any:
			name, _ := x["name"].(string)
			if _, open := x["allergens"]; listed && open {
				names = append(names, name)
			}
			for k, e := range x {
				walk(e, listed || k == "check_label")
			}
		case []any:
			for _, e := range x {
				walk(e, listed)
			}
		}
	}
	walk(v, false)
	return names
}

var (
	labelWord = regexp.MustCompile(`(?i)\b(?:labels?|packag\w+|ingredients? list|etikett\w*|zutatenliste\w*|zutatenverzeichnis\w*|(?:ver)?packung\w*)\b`)
	// beforeCooking is when to read a label ("before cooking", "bevor du
	// kochst"): it claims no cooking.
	beforeCooking = regexp.MustCompile(`(?i)\b(?:before|bevor|ehe|vor dem|vorm)\b[^.!?,;:]{0,30}?\b(?:cook\w*|koch\w*)`)
)

// saysLabel reports a sentence that names the label and an ingredient the
// turn's data holds as one to check, so no invented one passes.
func (t replyTurn) saysLabel(sentence string) bool {
	return labelWord.MatchString(sentence) && slices.ContainsFunc(t.open, func(name string) bool {
		short, _, _ := strings.Cut(name, ",") // "Bratwurst, raw" is told as "Bratwurst"
		short, _, _ = strings.Cut(short, "(")
		return namesFood(sentence, short)
	})
}
