package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/recipechange"
)

// recipeFigures are what a recipe change of the turn does to a portion.
type recipeFigures struct {
	name  string
	saved bool
	per   recipechange.PerPortion
}

// noteRecipe notes the figures of a create_variant or edit_recipe result, which
// the reply tells once in code (recipeLines). A preview that waits for the user's
// yes counts until the turn's next change.
func (t *replyTurn) noteRecipe(output json.RawMessage) {
	var r struct {
		Saved bool                     `json:"saved"`
		Name  string                   `json:"name"`
		After recipechange.Content     `json:"after"`
		Per   *recipechange.PerPortion `json:"per_portion"`
	}
	if json.Unmarshal(output, &r) != nil || r.Per == nil {
		return
	}
	t.recipes = slices.DeleteFunc(t.recipes, func(p recipeFigures) bool { return !p.saved })
	// A "yes" answers the message before it.
	asked := strings.Join(append([]string{t.user}, t.earlier[:min(1, len(t.earlier))]...), " ")
	if !r.Per.Shown && !recipechange.AsksFigures(asked) {
		return
	}
	if !r.Saved {
		r.Name = r.After.Name
	}
	t.recipes = append(t.recipes, recipeFigures{name: r.Name, saved: r.Saved, per: *r.Per})
}

// recipeLines are the lines of the turn's recipe changes, with the names when
// there are several.
func (t replyTurn) recipeLines(lg lang) []string {
	var out []string
	for _, r := range t.recipes {
		head, protein := "Per portion", "protein"
		if lg == langDE {
			head, protein = "Pro Portion", "Eiweiß"
		}
		if len(t.recipes) > 1 {
			head = food.Quote(r.name) + ", per portion"
			if lg == langDE {
				head = deQuote(r.name) + ", pro Portion"
			}
		}
		b, a := r.per.Before, r.per.After
		out = append(out, fmt.Sprintf("- %s: %d → %d kcal, %d → %d g %s.", head, b.Kcal, a.Kcal, b.ProteinG, a.ProteinG, protein))
	}
	return out
}
