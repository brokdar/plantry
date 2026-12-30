package agent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/recipechange"
)

// recipeChange is a recipe the turn changed, or an edit that waits for the
// user's yes because planned meals hold the recipe.
type recipeChange struct {
	from    int64 // the recipe the call was for
	name    string
	variant bool
	waits   bool
	per     *recipechange.PerPortion // nil when the reply has no line about it
}

// noteRecipe notes the result of create_variant or edit_recipe for the reply
// (recipeState, recipeLines). It replaces an edit of the same recipe that waited,
// also when the new call is blocked.
func (t *replyTurn) noteRecipe(tool string, input, output json.RawMessage) {
	var in recipeInput
	var r struct {
		Saved  bool                     `json:"saved"`
		Waits  bool                     `json:"needs_confirmation"`
		Name   string                   `json:"name"`
		Before recipechange.Content     `json:"before"`
		Per    *recipechange.PerPortion `json:"per_portion"`
	}
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(output, &r) != nil {
		return
	}
	t.recipes = slices.DeleteFunc(t.recipes, func(c recipeChange) bool { return c.waits && c.from == in.RecipeID })
	if !r.Saved && !r.Waits {
		return
	}
	c := recipeChange{from: in.RecipeID, name: r.Name, variant: tool == createVariantName, waits: r.Waits, per: r.Per}
	if r.Waits {
		c.name = r.Before.Name
	}
	asked := t.user
	if in.Confirmed && len(t.earlier) > 0 {
		asked += " " + t.earlier[0] // the wish this "yes" is for
	}
	if c.per != nil && !c.per.Shown && !recipechange.AsksFigures(asked) {
		c.per = nil
	}
	t.recipes = append(t.recipes, c)
}

// recipeState says in code what was saved when text, what is left of the
// model's, is empty, and asks about an edit that waits unless text has a question.
func (t replyTurn) recipeState(text string, lg lang) string {
	var saved, waits []string
	for _, c := range t.recipes {
		en, de := "The change to %s is saved.", "Die Änderung an %s ist gespeichert."
		if c.variant {
			en, de = "The variant %s is saved.", "Die Variante %s ist gespeichert."
		}
		if c.waits {
			en = "%s is on planned meals, so the change is not saved yet. Shall I change the recipe?"
			de = "%s ist schon eingeplant, deshalb ist die Änderung noch nicht gespeichert. Soll ich das Rezept so ändern?"
		}
		s := fmt.Sprintf(en, food.Quote(c.name))
		if lg == langDE {
			s = fmt.Sprintf(de, deQuote(c.name))
		}
		switch {
		case c.waits && !strings.Contains(text, "?"):
			waits = append(waits, s)
		case !c.waits && text == "":
			saved = append(saved, s)
		}
	}
	return strings.Join(append(saved, waits...), " ")
}

// recipeLines are the figures per portion of the turn's recipe changes, with the
// names when the turn changed or previewed several.
func (t replyTurn) recipeLines(lg lang) []string {
	var out []string
	for _, c := range t.recipes {
		if c.per == nil {
			continue
		}
		head, protein := "Per portion", "protein"
		if lg == langDE {
			head, protein = "Pro Portion", "Eiweiß"
		}
		if len(t.recipes) > 1 {
			head = food.Quote(c.name) + ", per portion"
			if lg == langDE {
				head = deQuote(c.name) + ", pro Portion"
			}
		}
		b, a := c.per.Before, c.per.After
		out = append(out, fmt.Sprintf("- %s: %d → %d kcal, %d → %d g %s.", head, b.Kcal, a.Kcal, b.ProteinG, a.ProteinG, protein))
	}
	return out
}
