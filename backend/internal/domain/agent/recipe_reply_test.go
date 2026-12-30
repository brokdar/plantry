package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xeipuuv/gojsonschema"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
)

// recipeCall is a scripted call of a recipe tool for a recipe, and its result.
type recipeCall struct {
	tool      string
	id        int
	confirmed bool
	result    json.RawMessage
}

// tellRecipes runs a turn with these calls and is the reply the user reads. said
// are the user's messages, the turn's own last.
func tellRecipes(t *testing.T, said []string, model string, calls ...recipeCall) string {
	t.Helper()
	ts := &ToolSet{offered: &offeredMemo{}, byName: map[string]*Tool{}, schemas: map[string]*gojsonschema.Schema{}}
	var turns []fake.Turn
	next := 0
	for _, name := range []string{createVariantName, editRecipeName} {
		require.NoError(t, ts.register(Tool{
			Name: name, Description: "test tool", Schema: json.RawMessage(`{"type":"object"}`),
			Handler: func(context.Context, json.RawMessage) (json.RawMessage, ToolEffect, error) {
				next++
				return calls[next-1].result, ToolEffectNone, nil
			},
		}))
	}
	for i, c := range calls {
		turn := scriptToolUseTurn(string(rune('a'+i)), c.tool)
		turn.Message.Content[0].ToolInput = mustJSON(map[string]any{"recipe_id": c.id, "confirmed": c.confirmed})
		turns = append(turns, turn)
	}
	req := makeReq(1)
	req.UserText, req.History, req.Tools = said[len(said)-1], labEarlier(said...), ts.Describe()
	repo := &memRepo{}
	require.NoError(t, runLoopRepo(t, req, fake.NewFromScript(&fake.Script{Turns: append(turns, scriptEndTurn(model))}), ts, repo))
	require.Equal(t, len(calls), next, "every call ran")
	msgs, _ := repo.ListMessages(context.Background(), 1)
	var blocks []struct{ Type, Text string }
	require.NoError(t, json.Unmarshal(msgs[len(msgs)-1].Content, &blocks))
	require.NotEmpty(t, blocks)
	return blocks[len(blocks)-1].Text
}

// savedRecipe is the result of a saved change: a portion goes from 610 kcal and
// 35 g to these figures.
func savedRecipe(name string, id, kcal, protein int, shown bool) json.RawMessage {
	return mustJSON(map[string]any{"saved": true, "name": name, "recipe_id": id, "per_portion": figuresTo(kcal, protein, shown)})
}

// waitingEdit is the result of an edit that waits for the user's yes.
func waitingEdit(name string, id, kcal, protein int, shown bool) json.RawMessage {
	return mustJSON(map[string]any{
		"saved": false, "needs_confirmation": true, "confirmed_dates": []string{"2026-11-03"}, "recipe_id": id,
		"before": map[string]any{"name": name}, "after": map[string]any{"name": name}, "per_portion": figuresTo(kcal, protein, shown),
	})
}

func figuresTo(kcal, protein int, shown bool) map[string]any {
	return map[string]any{"before": map[string]any{"kcal": 610, "protein_g": 35}, "after": map[string]any{"kcal": kcal, "protein_g": protein}, "shown": shown}
}

const (
	figuresEN = "- Per portion: 610 → 680 kcal, 35 → 45 g protein."
	figuresDE = "- Pro Portion: 610 → 680 kcal, 35 → 45 g Eiweiß."
)

// The program says once what a changed recipe does to a portion, after the
// model's text and in the user's language.
func TestRun_RecipeChangeTellsFiguresPerPortion(t *testing.T) {
	t.Parallel()
	variant := func(shown bool, kcal, protein int) recipeCall {
		return recipeCall{tool: createVariantName, id: 9, result: savedRecipe("Tofu-Pfanne, neu", 10, kcal, protein, shown)}
	}
	more, still := variant(true, 680, 45), variant(false, 612, 35)
	edit := recipeCall{tool: editRecipeName, id: 9, result: savedRecipe("Tofu-Pfanne", 9, 680, 45, true)}
	waits := recipeCall{tool: editRecipeName, id: 9, result: waitingEdit("Tofu-Pfanne", 9, 680, 45, true)}
	unknown := recipeCall{tool: createVariantName, id: 9, result: json.RawMessage(`{"saved":true,"name":"X","recipe_id":10}`)}
	for _, c := range []struct {
		name, user, model, want string
		call                    recipeCall
	}{
		{"english", "make the tofu pan with more protein", "I saved a variant with more tofu.", "I saved a variant with more tofu.\n\n" + figuresEN, more},
		{"german", "mach die Tofu-Pfanne mit mehr Eiweiß", "Die Variante ist gespeichert.", "Die Variante ist gespeichert.\n\n" + figuresDE, more},
		{"an invented figure goes", "make it spicier", "I saved a variant. It has 52 g of protein.", "I saved a variant.\n\n" + figuresEN, more},
		{"the program's own figure passes", "make it spicier", "A portion now has 45 g of protein.", "A portion now has 45 g of protein.\n\n" + figuresEN, more},
		{"an edit", "change the recipe: more tofu", "The recipe is changed.", "The recipe is changed.\n\n" + figuresEN, edit},
		{"an edit that waits for a yes", "change the recipe: more tofu", "It is on planned meals. Shall I change it?", "It is on planned meals. Shall I change it?\n\n" + figuresEN, waits},
		{"nothing moved", "make it spicier", "I saved a variant.", "I saved a variant.", still},
		{"nothing moved, but the user asked for it", "make it lighter", "I saved a variant.", "I saved a variant.\n\n- Per portion: 610 → 612 kcal, 35 → 35 g protein.", still},
		{"nothing known", "make it lighter", "I saved a variant.", "I saved a variant.", unknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.want, tellRecipes(t, []string{c.user}, c.model, c.call))
		})
	}
}

// The figures alone would read as done, or say of nothing what it is about: when
// the model's text is dropped, code says what was saved and what waits.
func TestRun_RecipeChangeWithoutModelTextSaysItsState(t *testing.T) {
	t.Parallel()
	const (
		asksEN = "\"Tofu-Pfanne\" is on planned meals, so the change is not saved yet. Shall I change the recipe?"
		asksDE = "„Tofu-Pfanne“ ist schon eingeplant, deshalb ist die Änderung noch nicht gespeichert. Soll ich das Rezept so ändern?"
	)
	waits := recipeCall{tool: editRecipeName, id: 9, result: waitingEdit("Tofu-Pfanne", 9, 680, 45, true)}
	quiet := recipeCall{tool: editRecipeName, id: 9, result: waitingEdit("Tofu-Pfanne", 9, 612, 35, false)}
	edit := recipeCall{tool: editRecipeName, id: 9, result: savedRecipe("Tofu-Pfanne", 9, 680, 45, true)}
	variant := recipeCall{tool: createVariantName, id: 9, result: savedRecipe("Tofu-Pfanne, neu", 10, 680, 45, true)}
	for _, c := range []struct {
		name, user, model, want string
		call                    recipeCall
	}{
		{"a preview waits, german", "ändere das Rezept: mehr Tofu", "Eine Portion hat damit 70 kcal mehr, soll ich das Rezept so speichern?", asksDE + "\n\n" + figuresDE, waits},
		{"a preview waits, english", "change the recipe: more tofu", "A portion has 70 kcal more, shall I save it?", asksEN + "\n\n" + figuresEN, waits},
		{"a preview waits, only the question was dropped", "change the recipe: more tofu", "More tofu suits it. A portion has 70 kcal more, shall I save it?", "More tofu suits it.\n\n" + asksEN + "\n\n" + figuresEN, waits},
		{"a preview waits, nothing moved", "change the recipe: spicier", "A portion has 70 kcal more, shall I save it?", asksEN, quiet},
		{"an edit is saved, german", "ändere das Rezept: mehr Tofu", "Eine Portion hat damit 70 kcal mehr.", "Die Änderung an „Tofu-Pfanne“ ist gespeichert.\n\n" + figuresDE, edit},
		{"an edit is saved, english", "change the recipe: more tofu", "A portion has 70 kcal more.", "The change to \"Tofu-Pfanne\" is saved.\n\n" + figuresEN, edit},
		{"a variant is saved, german", "mach es schärfer", "Eine Portion hat damit 70 kcal mehr.", "Die Variante „Tofu-Pfanne, neu“ ist gespeichert.\n\n" + figuresDE, variant},
		{"a variant is saved, english", "make it spicier", "It has 52 g of protein.", "The variant \"Tofu-Pfanne, neu\" is saved.\n\n" + figuresEN, variant},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.want, tellRecipes(t, []string{c.user}, c.model, c.call))
		})
	}
}

// A preview is replaced by the next call for the same recipe, whatever comes of
// it, and by no call for another recipe.
func TestRun_RecipePreviewsOfOneTurn(t *testing.T) {
	t.Parallel()
	first := recipeCall{tool: editRecipeName, id: 9, result: waitingEdit("Pan", 9, 900, 60, true)}
	blocked := recipeCall{tool: editRecipeName, id: 9, result: json.RawMessage(`{"saved":false,"recipe_id":9,"before":{"name":"Pan"},"after":{"name":"Pan"},"check":{"blocks":[{"code":"allergen"}]}}`)}
	unknown := recipeCall{tool: editRecipeName, id: 9, confirmed: true, result: json.RawMessage(`{"saved":true,"name":"Pan","recipe_id":9}`)}
	saved := recipeCall{tool: editRecipeName, id: 9, confirmed: true, result: savedRecipe("Pan", 9, 680, 45, true)}
	soup := recipeCall{tool: createVariantName, id: 7, result: savedRecipe("Soup with tofu", 8, 680, 45, true)}
	quiet := recipeCall{tool: createVariantName, id: 7, result: savedRecipe("Soup with chili", 8, 612, 35, false)}
	const waits = "- \"Pan\", per portion: 610 → 900 kcal, 35 → 60 g protein."
	for _, c := range []struct {
		name, model, want string
		calls             []recipeCall
	}{
		{"the corrected call is blocked", "The rules do not allow it.", "The rules do not allow it.", []recipeCall{first, blocked}},
		{"the corrected call has no figures", "The recipe is changed.", "The recipe is changed.", []recipeCall{first, unknown}},
		{"the corrected call is saved", "The recipe is changed.", "The recipe is changed.\n\n" + figuresEN, []recipeCall{first, saved}},
		{"another recipe is saved", "The soup is saved. Shall I change the pan?", "The soup is saved. Shall I change the pan?\n\n" + waits + "\n- \"Soup with tofu\", per portion: 610 → 680 kcal, 35 → 45 g protein.", []recipeCall{first, soup}},
		{"another recipe has no line", "The soup is saved. Shall I change the pan?", "The soup is saved. Shall I change the pan?\n\n" + waits, []recipeCall{first, quiet}},
		{"two variants of one recipe", "Both are saved.", "Both are saved.\n\n- \"Soup with tofu\", per portion: 610 → 680 kcal, 35 → 45 g protein.\n- \"Soup with tofu\", per portion: 610 → 680 kcal, 35 → 45 g protein.", []recipeCall{soup, soup}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.want, tellRecipes(t, []string{"change the recipe please"}, c.model, c.calls...))
		})
	}
}

// Only a "yes" to an edit speaks of the message before it.
func TestRun_RecipeFiguresOfAnEarlierWish(t *testing.T) {
	t.Parallel()
	still := savedRecipe("Pan", 9, 612, 35, false)
	line := "- Per portion: 610 → 612 kcal, 35 → 35 g protein."
	assert.Equal(t, "The recipe is changed.\n\n"+line,
		tellRecipes(t, []string{"change the recipe: fewer calories", "yes please"}, "The recipe is changed.", recipeCall{tool: editRecipeName, id: 9, confirmed: true, result: still}))
	assert.Equal(t, "I saved a variant.",
		tellRecipes(t, []string{"how many calories are in the soup?", "make the pan spicier"}, "I saved a variant.", recipeCall{tool: createVariantName, id: 9, result: still}))
}

// With a plan change in the same turn the facts of the plan follow, the offer
// stays last.
func TestComposeReply_RecipeFiguresWithAPlanChange(t *testing.T) {
	t.Parallel()
	plan := replyTurn{user: "more tofu, and put it on Friday", numbers: map[string]bool{}, write: true, block: &replyBlock{
		facts: []fact{{Class: classChanged, Kind: kindMeal, Status: statusOK, EN: "Fri 27 Nov dinner: A replaced by B.", DE: "x"}},
		offer: &offerLine{EN: "I can also add bread.", DE: "x"},
	}}
	plan.noteRecipe(createVariantName, json.RawMessage(`{"recipe_id":9}`), savedRecipe("Pan", 10, 680, 45, true))
	assert.Equal(t, "Done.\n\n"+figuresEN+"\n- Fri 27 Nov dinner: A replaced by B.\n\nI can also add bread.", composeReply("Done.", plan))
	assert.Equal(t, "The variant \"Pan\" is saved.\n\n"+figuresEN+"\n- Fri 27 Nov dinner: A replaced by B.\n\nI can also add bread.", composeReply("", plan))
}
