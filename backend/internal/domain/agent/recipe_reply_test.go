package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
)

// perPortion is a recipe tool's result with these figures.
func perPortion(saved bool, name string, shown bool, kcal, protein [2]int) json.RawMessage {
	fig := func(i int) map[string]any { return map[string]any{"kcal": kcal[i], "protein_g": protein[i]} }
	return mustJSON(map[string]any{
		"saved": saved, "name": name, "recipe_id": 9,
		"per_portion": map[string]any{"before": fig(0), "after": fig(1), "shown": shown},
	})
}

// The program says once what a changed recipe does to a portion, after the
// model's text and in the user's language.
func TestRun_RecipeChangeTellsFiguresPerPortion(t *testing.T) {
	t.Parallel()
	more := perPortion(true, "Tofu-Pfanne mit mehr Tofu", true, [2]int{610, 680}, [2]int{35, 45})
	still := perPortion(true, "Tofu-Pfanne, scharf", false, [2]int{610, 612}, [2]int{35, 35})
	const en, de = "- Per portion: 610 → 680 kcal, 35 → 45 g protein.", "- Pro Portion: 610 → 680 kcal, 35 → 45 g Eiweiß."
	for _, c := range []struct {
		name, tool, user, model, want string
		result                        json.RawMessage
	}{
		{"english", "create_variant", "make the tofu pan with more protein", "I saved a variant with more tofu.", "I saved a variant with more tofu.\n\n" + en, more},
		{"german", "create_variant", "mach die Tofu-Pfanne mit mehr Eiweiß", "Die Variante ist gespeichert.", "Die Variante ist gespeichert.\n\n" + de, more},
		{"an invented figure goes", "create_variant", "make it spicier", "I saved a variant. It has 52 g of protein.", "I saved a variant.\n\n" + en, more},
		{"the program's own figure passes", "create_variant", "make it spicier", "A portion now has 45 g of protein.", "A portion now has 45 g of protein.\n\n" + en, more},
		{"no text of the model's own", "create_variant", "make it spicier", "It has 52 g of protein.", en, more},
		{"an edit", "edit_recipe", "change the recipe: more tofu", "The recipe is changed.", "The recipe is changed.\n\n" + en, more},
		{"an edit that waits for a yes", "edit_recipe", "change the recipe: more tofu", "It is on planned meals. Shall I change it?", "It is on planned meals. Shall I change it?\n\n" + en, perPortion(false, "", true, [2]int{610, 680}, [2]int{35, 45})},
		{"nothing moved", "create_variant", "make it spicier", "I saved a variant.", "I saved a variant.", still},
		{"nothing moved, but the user asked for it", "create_variant", "make it lighter", "I saved a variant.", "I saved a variant.\n\n- Per portion: 610 → 612 kcal, 35 → 35 g protein.", still},
		{"nothing known", "create_variant", "make it lighter", "I saved a variant.", "I saved a variant.", json.RawMessage(`{"saved":true,"name":"X","recipe_id":9}`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ts := minimalToolSet(t, c.tool, c.result, ToolEffectNone, nil)
			client := fake.NewFromScript(&fake.Script{Turns: []fake.Turn{scriptToolUseTurn("t1", c.tool), scriptEndTurn(c.model)}})
			req := makeReq(1)
			req.UserText = c.user
			req.Tools = ts.Describe()
			repo := &memRepo{}
			require.NoError(t, runLoopRepo(t, req, client, ts, repo))
			msgs, _ := repo.ListMessages(context.Background(), 1)
			var blocks []struct{ Type, Text string }
			require.NoError(t, json.Unmarshal(msgs[len(msgs)-1].Content, &blocks))
			require.NotEmpty(t, blocks)
			assert.Equal(t, c.want, blocks[len(blocks)-1].Text)
		})
	}
}

func TestComposeReply_FiguresOfRecipesInOneTurn(t *testing.T) {
	t.Parallel()
	a := perPortion(true, "Pan with tofu", true, [2]int{610, 680}, [2]int{35, 45})
	b := perPortion(true, "Pan with oil", true, [2]int{610, 900}, [2]int{35, 35})
	preview := perPortion(false, "", true, [2]int{610, 700}, [2]int{35, 46})

	two := replyTurn{user: "two variants please", numbers: map[string]bool{}}
	two.noteRecipe(a)
	two.noteRecipe(b)
	assert.Equal(t, "Both are saved.\n\n- \"Pan with tofu\", per portion: 610 → 680 kcal, 35 → 45 g protein.\n- \"Pan with oil\", per portion: 610 → 900 kcal, 35 → 35 g protein.",
		composeReply("Both are saved.", two))

	// A preview the turn then saved, in another form, is not told.
	yes := replyTurn{user: "change it", numbers: map[string]bool{}}
	yes.noteRecipe(preview)
	yes.noteRecipe(a)
	assert.Equal(t, "Saved.\n\n- Per portion: 610 → 680 kcal, 35 → 45 g protein.", composeReply("Saved.", yes))

	// With a plan change in the same turn the facts of the plan follow, the offer stays last.
	plan := replyTurn{user: "more tofu, and put it on Friday", numbers: map[string]bool{}, write: true, block: &replyBlock{
		facts: []fact{{Class: classChanged, Kind: kindMeal, Status: statusOK, EN: "Fri 27 Nov dinner: A replaced by B.", DE: "x"}},
		offer: &offerLine{EN: "I can also add bread.", DE: "x"},
	}}
	plan.noteRecipe(a)
	assert.Equal(t, "Done.\n\n- Per portion: 610 → 680 kcal, 35 → 45 g protein.\n- Fri 27 Nov dinner: A replaced by B.\n\nI can also add bread.", composeReply("Done.", plan))
}
