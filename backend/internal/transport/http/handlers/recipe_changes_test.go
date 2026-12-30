package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodevent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/llm"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/domain/recipechange"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// rcEnv is the shop environment plus the recipe change endpoints: a Curry
// recipe of matched leaves and a fake provider answering the ask tool.
type rcEnv struct {
	*subEnv
	curry *food.Food
	svc   *recipechange.Service
	prof  *profile.Service
	model *fake.Client
}

func askTurn(input string) fake.Turn {
	return fake.Turn{
		ForTool: recipechange.AskTool, StopReason: "tool_use",
		Message: fake.ScriptedMessage{Content: []fake.ScriptedBlock{{
			Type: "tool_use", ToolUseID: "toolu_1", ToolName: recipechange.AskTool, ToolInput: json.RawMessage(input),
		}}},
	}
}

func newRCEnv(t *testing.T, turns ...fake.Turn) *rcEnv {
	t.Helper()
	ctx := context.Background()
	se := newSubEnv(t)
	leaf := func(name string, kcal float64) *food.Food {
		src := food.SourceManual
		p, f, c := 5.0, 5.0, 5.0
		lf := &food.Food{Name: name, Kind: food.KindLeaf, Source: &src, Kcal100g: &kcal, Protein100g: &p, Fat100g: &f, Carbs100g: &c}
		require.NoError(t, se.foods.Create(ctx, lf))
		return lf
	}
	chickpeas, tomato := leaf("Chickpeas", 120), leaf("Tomato", 18)
	leaf("Coconut yoghurt", 110)
	leaf("Chili flakes", 280)
	leaf("Walnuts", 650)
	ref := 4.0
	curry := &food.Food{Name: "Curry", Kind: food.KindComposed, ReferencePortions: &ref, Children: []food.FoodComponent{
		{ChildID: chickpeas.ID, Amount: 400, Unit: "g", Grams: 400},
		{ChildID: tomato.ID, Amount: 300, Unit: "g", Grams: 300, SortOrder: 1},
	}, Instructions: []food.Instruction{{StepNumber: 1, Text: "Simmer everything for 20 minutes."}}}
	require.NoError(t, se.foods.Create(ctx, curry))

	runs := sqlite.NewAIRunRepo(se.db)
	rec := airun.NewRecorder(runs, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
	client := fake.NewFromScript(&fake.Script{Turns: turns})
	prof := profile.NewService(sqlite.NewProfileRepo(se.db))
	restorers := map[foodevent.Kind]foodevent.Restorer{}
	events := foodevent.NewService(sqlite.NewTxRunner(se.db), sqlite.NewFoodEventRepo(se.db), restorers, nil)
	svc := recipechange.NewService(se.foods, sqlite.NewFoodOriginRepo(se.db), food.NewMatcher(se.foods, nil, nil),
		sqlite.NewRecipeChangeRepo(se.db), prof, events).WithModel(llm.StaticResolver(rec.Meter(client, "fake"), "fake-model"), rec)
	restorers[foodevent.KindRecipeContent] = svc
	now := day(t, "2026-11-01")
	svc.Now = func() time.Time { return now }

	h := handlers.NewRecipeChangeHandler(svc)
	r := chi.NewRouter()
	r.Post("/api/foods/{id}/ask", h.Ask)
	r.Post("/api/foods/{id}/edit", h.Edit)
	r.Get("/api/foods/{id}/check", h.Check)
	r.Get("/api/foods/{id}/changes", h.Changes)
	r.Post("/api/food-events/revert", handlers.NewFoodEventHandler(events).Revert)
	se.api = r
	return &rcEnv{subEnv: se, curry: curry, svc: svc, prof: prof, model: client}
}

func (e *rcEnv) path(id int64, rest string) string {
	return "/api/foods/" + strconv.FormatInt(id, 10) + rest
}

const spicyVariant = `{"kind":"variant","recipe":{"name":"Spicy curry with coconut yoghurt",
 "ingredients":["400 g chickpeas","300 g tomato","150 g coconut yoghurt","1 tsp chili flakes"],
 "steps":["Simmer everything for 20 minutes.","Stir in the coconut yoghurt."],
 "changes":["Added chili flakes for heat.","Coconut yoghurt cools and thickens."]}}`

func TestRecipeChange_VariantHasChangesListOnlyMatchedLinesAndUndo(t *testing.T) {
	t.Parallel()
	e := newRCEnv(t, askTurn(spicyVariant))
	ctx := context.Background()

	code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": "spicier, with coconut yoghurt"})
	require.Equal(t, http.StatusOK, code, out)
	assert.Equal(t, "variant", out["kind"])
	v := out["variant"].(map[string]any)
	id := int64(v["food_id"].(float64))
	require.NotZero(t, id, "the variant is saved: %v", v)
	assert.Len(t, v["changes"], 2)

	got, err := e.foods.Get(ctx, id)
	require.NoError(t, err)
	base, err := e.foods.Get(ctx, e.curry.ID)
	require.NoError(t, err)
	require.NotNil(t, base.VariantGroupID)
	assert.Equal(t, base.VariantGroupID, got.VariantGroupID, "the variant is in the recipe's group")
	assert.False(t, got.Archived, "a filled variant is visible")
	require.Len(t, got.Children, 4)
	for _, c := range got.Children {
		leaf, err := e.foods.Get(ctx, c.ChildID)
		require.NoError(t, err)
		assert.NotNil(t, leaf.Kcal100g, "every line is a food with nutrition: %s", c.ChildName)
	}
	assert.Len(t, got.Instructions, 2)

	code, ch := e.do(t, http.MethodGet, e.path(id, "/changes"), nil)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, []any{"Added chili flakes for heat.", "Coconut yoghurt cools and thickens."}, ch["items"])

	code, _ = e.do(t, http.MethodPost, "/api/food-events/revert", v["undo"])
	require.Equal(t, http.StatusOK, code)
	_, err = e.foods.Get(ctx, id)
	assert.ErrorIs(t, err, domain.ErrNotFound, "Undo removes the variant")
}

func TestRecipeChange_GateBlockSavesNothing(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		turn    string
		allergy bool
		code    string
	}{
		"unmatched line": {turn: `{"kind":"variant","recipe":{"name":"Curry X","ingredients":["400 g chickpeas","20 g unicornium powder"],"steps":["Simmer."],"changes":["Added unicornium."]}}`},
		"allergen":       {turn: `{"kind":"variant","recipe":{"name":"Nutty curry","ingredients":["400 g chickpeas","300 g tomato","50 g walnuts"],"steps":["Simmer."],"changes":["Added walnuts for crunch."]}}`, allergy: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRCEnv(t, askTurn(tc.turn))
			if tc.allergy {
				p, err := e.prof.Get(context.Background())
				require.NoError(t, err)
				p.DietaryRestrictions = []string{"nuts allergy"}
				_, err = e.prof.Update(context.Background(), p)
				require.NoError(t, err)
			}
			before, err := e.foods.List(context.Background(), food.ListQuery{Kind: food.KindComposed, Limit: 100})
			require.NoError(t, err)
			code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": "change it"})
			require.Equal(t, http.StatusOK, code, out)
			v := out["variant"].(map[string]any)
			assert.Zero(t, v["food_id"], "a block saves nothing")
			check := v["check"].(map[string]any)
			assert.NotEmpty(t, check["blocks"], "the check says why")
			after, err := e.foods.List(context.Background(), food.ListQuery{Kind: food.KindComposed, Limit: 100})
			require.NoError(t, err)
			assert.Equal(t, before.Total, after.Total)
		})
	}
}

func TestRecipeChange_EditPreviewDiffConfirmedPlatesAndUndo(t *testing.T) {
	t.Parallel()
	e := newRCEnv(t, askTurn(`{"kind":"edit","recipe":{"name":"Curry","ingredients":["400 g chickpeas","400 g tomato"],"steps":["Simmer everything for 25 minutes."],"changes":["More tomato for a saucier curry."]}}`))
	ctx := context.Background()
	one := 1.0
	p, err := e.plates.Create(ctx, plate.PlateInput{
		Date: day(t, "2026-11-04"), SlotID: e.slotID, Eaters: &one,
		Components: []plate.PlateComponent{{FoodID: e.curry.ID, Portions: &one}},
	})
	require.NoError(t, err)
	_, err = e.db.Exec(`UPDATE plates SET state = 'confirmed' WHERE id = ?`, p.ID)
	require.NoError(t, err)

	code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": "change the recipe itself: more tomato"})
	require.Equal(t, http.StatusOK, code, out)
	require.Equal(t, "edit", out["kind"])
	pv := out["preview"].(map[string]any)
	assert.Equal(t, []any{"2026-11-04"}, pv["confirmed_dates"], "the confirmed plate is named before saving")
	assert.Equal(t, []any{"400 g Chickpeas", "300 g Tomato"}, pv["before"].(map[string]any)["ingredients"])
	assert.Equal(t, []any{"400 g chickpeas", "400 g tomato"}, pv["after"].(map[string]any)["ingredients"])
	got, err := e.foods.Get(ctx, e.curry.ID)
	require.NoError(t, err)
	assert.InDelta(t, 300, got.Children[1].Grams, 0.01, "the preview writes nothing")

	code, res := e.do(t, http.MethodPost, e.path(e.curry.ID, "/edit"), out["proposal"])
	require.Equal(t, http.StatusOK, code, res)
	got, err = e.foods.Get(ctx, e.curry.ID)
	require.NoError(t, err)
	assert.InDelta(t, 400, got.Children[1].Grams, 0.01)
	assert.Equal(t, "Simmer everything for 25 minutes.", got.Instructions[0].Text)

	code, _ = e.do(t, http.MethodPost, "/api/food-events/revert", res["undo"])
	require.Equal(t, http.StatusOK, code)
	got, err = e.foods.Get(ctx, e.curry.ID)
	require.NoError(t, err)
	assert.InDelta(t, 300, got.Children[1].Grams, 0.01, "Undo restores the lines")
	assert.Equal(t, "Simmer everything for 20 minutes.", got.Instructions[0].Text)
	code, ch := e.do(t, http.MethodGet, e.path(e.curry.ID, "/changes"), nil)
	require.Equal(t, http.StatusOK, code)
	assert.Empty(t, ch["items"], "Undo restores the changes list")
}

// The recipe page gets the figures of a portion before and after, for a variant
// and for an edit it may still save. They are shown when they move, and also when
// they do not but the user asked about them.
func TestRecipeChange_SaysTheFiguresPerPortion(t *testing.T) {
	t.Parallel()
	const lines = `"ingredients":["400 g chickpeas","310 g tomato"],"steps":["Simmer everything for 20 minutes."],"changes":["A bit more tomato."]}}`
	for name, tc := range map[string]struct {
		kind, field, request string
		shown                bool
	}{
		"variant":                 {"variant", "variant", "a little more tomato", false},
		"variant, asked for it":   {"variant", "variant", "make it lighter", true},
		"edit":                    {"edit", "preview", "change the recipe: a little more tomato", false},
		"edit, asked for it (de)": {"edit", "preview", "ändere das Rezept: mehr Eiweiß", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRCEnv(t, askTurn(`{"kind":"`+tc.kind+`","recipe":{"name":"Curry with tomato",`+lines))
			code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": tc.request})
			require.Equal(t, http.StatusOK, code, out)
			assert.Equal(t, map[string]any{
				"before": map[string]any{"kcal": 134.0, "protein_g": 9.0},
				"after":  map[string]any{"kcal": 134.0, "protein_g": 9.0},
				"shown":  tc.shown,
			}, out[tc.field].(map[string]any)["per_portion"])
		})
	}
}

func TestRecipeChange_CheckNeedsNoModel(t *testing.T) {
	t.Parallel()
	e := newRCEnv(t) // no scripted turn: a model call would fail
	code, out := e.do(t, http.MethodGet, e.path(e.curry.ID, "/check"), nil)
	require.Equal(t, http.StatusOK, code, out)
	assert.Len(t, out["lines"], 2)
	for _, l := range out["lines"].([]any) {
		assert.Equal(t, true, l.(map[string]any)["matched"])
	}
	assert.Empty(t, out["blocks"])
}

const editTurn = `{"kind":"edit","recipe":{"name":"Curry","ingredients":["400 g chickpeas","400 g tomato"],"steps":["Simmer everything for 25 minutes."],"changes":["More tomato for a saucier curry."]}}`

// Undo of an in-place edit refuses once the recipe was edited by hand.
func TestRecipeChange_UndoRefusedAfterManualEdit(t *testing.T) {
	t.Parallel()
	e := newRCEnv(t, askTurn(editTurn))
	ctx := context.Background()
	code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": "change the recipe itself: more tomato"})
	require.Equal(t, http.StatusOK, code, out)
	code, res := e.do(t, http.MethodPost, e.path(e.curry.ID, "/edit"), out["proposal"])
	require.Equal(t, http.StatusOK, code, res)

	got, err := e.foods.Get(ctx, e.curry.ID)
	require.NoError(t, err)
	got.Instructions[0].Text = "Simmer for 30 minutes."
	require.NoError(t, e.foods.Update(ctx, got))

	code, body := e.do(t, http.MethodPost, "/api/food-events/revert", res["undo"])
	assert.Equal(t, http.StatusConflict, code, body)
	got, err = e.foods.Get(ctx, e.curry.ID)
	require.NoError(t, err)
	assert.Equal(t, "Simmer for 30 minutes.", got.Instructions[0].Text, "the manual edit stays")
}

// Undo of a variant refuses to delete it once it was edited by hand.
func TestRecipeChange_UndoVariantRefusedAfterManualEdit(t *testing.T) {
	t.Parallel()
	e := newRCEnv(t, askTurn(spicyVariant))
	ctx := context.Background()
	code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": "spicier, with coconut yoghurt"})
	require.Equal(t, http.StatusOK, code, out)
	v := out["variant"].(map[string]any)
	id := int64(v["food_id"].(float64))

	got, err := e.foods.Get(ctx, id)
	require.NoError(t, err)
	got.Name = "My spicy curry"
	require.NoError(t, e.foods.Update(ctx, got))

	code, body := e.do(t, http.MethodPost, "/api/food-events/revert", v["undo"])
	assert.Equal(t, http.StatusConflict, code, body)
	_, err = e.foods.Get(ctx, id)
	require.NoError(t, err, "the edited variant stays")
}

// The user's word on a stored ingredient decides the check of a changed
// recipe and of a recipe as it is: in a variant, which holds the same
// ingredient, and after an Undo.
func TestRecipeChange_UsersAllergenWordDecidesTheCheck(t *testing.T) {
	t.Parallel()
	nutty := askTurn(`{"kind":"variant","recipe":{"name":"Nutty curry","ingredients":["400 g chickpeas","300 g tomato","50 g walnuts"],"steps":["Simmer."],"changes":["Added walnuts for crunch."]}}`)
	e := newRCEnv(t, nutty)
	ctx := context.Background()
	p, err := e.prof.Get(ctx)
	require.NoError(t, err)
	p.DietaryRestrictions = []string{"nuts allergy"}
	_, err = e.prof.Update(ctx, p)
	require.NoError(t, err)
	say := func(name string, holds bool) {
		t.Helper()
		id, err := e.foods.LeafIDByName(ctx, name)
		require.NoError(t, err)
		_, err = e.foods.SetAllergens(ctx, id, map[string]*bool{"nuts": &holds})
		require.NoError(t, err)
	}
	blocks := func(id int64) []any {
		t.Helper()
		code, out := e.do(t, http.MethodGet, e.path(id, "/check"), nil)
		require.Equal(t, http.StatusOK, code, out)
		return out["blocks"].([]any)
	}

	say("Walnuts", false)
	code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/ask"), map[string]string{"request": "crunchier"})
	require.Equal(t, http.StatusOK, code, out)
	variant := int64(out["variant"].(map[string]any)["food_id"].(float64))
	require.NotZero(t, variant, "the user says these hold no nuts: %v", out)
	assert.Empty(t, blocks(variant))
	say("Walnuts", true)
	assert.Len(t, blocks(variant), 1)

	require.Empty(t, blocks(e.curry.ID))
	say("Tomato", true)
	require.Len(t, blocks(e.curry.ID), 1)
	code, res := e.do(t, http.MethodPost, e.path(e.curry.ID, "/edit"), map[string]any{
		"name": "Curry", "ingredients": []string{"400 g chickpeas"}, "steps": []string{"Simmer."}, "changes": []string{"No tomato."},
	})
	require.Equal(t, http.StatusOK, code, res)
	require.Empty(t, blocks(e.curry.ID))
	code, _ = e.do(t, http.MethodPost, "/api/food-events/revert", res["undo"])
	require.Equal(t, http.StatusOK, code)
	assert.Len(t, blocks(e.curry.ID), 1, "Undo brings the tomato back with its word")
}

// Asked "is this safe for my celery allergy?" the model saw the ingredient lines
// only: neither the household's allergens, nor which ingredient holds one, which
// only the label can judge, nor what the user said about one.
func TestRecipeChange_AskKnowsTheAllergens(t *testing.T) {
	t.Parallel()
	answer := askTurn(`{"kind":"answer","answer":"Check the label of the Bratwurst."}`)
	e := newRCEnv(t, answer, answer, answer)
	ctx := context.Background()
	src := food.SourceManual
	leaves := map[string]int64{}
	ref := 2.0
	pan := &food.Food{Name: "Pan", Kind: food.KindComposed, ReferencePortions: &ref}
	stock := &food.Food{Name: "Stock", Kind: food.KindComposed, ReferencePortions: &ref}
	for i, name := range []string{"Bratwurst", "Ketchup", "Knollensellerie", "Reis"} {
		lf := &food.Food{Name: name, Kind: food.KindLeaf, Source: &src}
		require.NoError(t, e.foods.Create(ctx, lf))
		leaves[name] = lf.ID
		in := pan
		if name == "Knollensellerie" {
			in = stock
		}
		in.Children = append(in.Children, food.FoodComponent{ChildID: lf.ID, Amount: 100, Unit: "g", Grams: 100, SortOrder: i})
	}
	require.NoError(t, e.foods.Create(ctx, stock))
	pan.Children = append(pan.Children, food.FoodComponent{ChildID: stock.ID, Amount: 100, Unit: "g", Grams: 100, SortOrder: 9})
	require.NoError(t, e.foods.Create(ctx, pan))
	free := false
	_, err := e.foods.SetAllergens(ctx, leaves["Ketchup"], map[string]*bool{"celery": &free})
	require.NoError(t, err)

	// ask is the prompt of the question for a household with the chips.
	ask := func(chips ...string) (system, user string) {
		t.Helper()
		p, err := e.prof.Get(ctx)
		require.NoError(t, err)
		p.DietaryRestrictions = chips
		_, err = e.prof.Update(ctx, p)
		require.NoError(t, err)
		code, out := e.do(t, http.MethodPost, e.path(pan.ID, "/ask"), map[string]string{"request": "Is this safe for my celery allergy?"})
		require.Equal(t, http.StatusOK, code, out)
		reqs := e.model.Requests()
		last := reqs[len(reqs)-1]
		return last.System, last.Messages[0].Content[0].Text
	}
	without, user := ask()
	assert.NotContains(t, without, "allerg")
	other, _ := ask("low carb")
	assert.Equal(t, without, other, "a chip that names no allergen")

	system, sameUser := ask("Sellerie", "low carb")
	assert.Equal(t, user, sameUser)
	added, ok := strings.CutPrefix(system, without)
	require.True(t, ok, system)
	assert.Contains(t, added, `"Sellerie", that is celery`)
	assert.Contains(t, added, "\n- \"Bratwurst\": check the label for celery\n")
	assert.Contains(t, added, "\n- \"Ketchup\": the user says it is free of celery\n")
	assert.Contains(t, added, "\n- \"Knollensellerie\": holds celery\n", "also of a recipe inside the recipe")
	assert.NotContains(t, added, "Reis")
	assert.NotContains(t, added, "low carb")
	assert.Contains(t, added, "Never call the recipe safe or free of an allergen")
	// Asked with a real model, rice and lentils got a label warning too, which
	// buries the real ones, and a household got "laut Ihrer Angabe".
	assert.Contains(t, added, "Never name one of those others, and never ask to check its label")
	assert.Contains(t, added, "at most one short closing sentence")
	assert.Contains(t, without, `in German say "du", never "Sie"`)
	// "Make it celery-free" brought the same sausage as "ohne Sellerie".
	assert.Contains(t, without, "When no food, amount or step would change (only \"check the label\") and the user asks for no new name")
}

// twice is a matcher that brings one online food for every line, implausible
// for its name, so the second is not taken for the first.
type twice struct{}

func (twice) Match(_ context.Context, req food.MatchRequest) (*food.MatchResult, error) {
	res := &food.MatchResult{}
	for i, l := range req.Lines {
		kcal, macro := 150.0, 5.0
		res.Lines = append(res.Lines, food.LineMatch{Grams: &l.Amount, Candidates: []food.Candidate{{
			Name: l.Name, Source: food.SourceFDC, FdcID: 9000 + i, Kcal100g: &kcal, Protein100g: &macro, Fat100g: &macro, Carbs100g: &macro,
		}}})
	}
	return res, nil
}

// A name clash of a new ingredient read "an ingredient with this name already
// exists" on a request to change a recipe.
func TestRecipeChange_NameClashIsAboutTheRecipe(t *testing.T) {
	t.Parallel()
	e := newRCEnv(t)
	events := foodevent.NewService(sqlite.NewTxRunner(e.db), sqlite.NewFoodEventRepo(e.db), map[foodevent.Kind]foodevent.Restorer{}, nil)
	svc := recipechange.NewService(e.foods, sqlite.NewFoodOriginRepo(e.db), twice{}, sqlite.NewRecipeChangeRepo(e.db), e.prof, events)
	r := chi.NewRouter()
	r.Post("/api/foods/{id}/edit", handlers.NewRecipeChangeHandler(svc).Edit)
	e.api = r
	code, out := e.do(t, http.MethodPost, e.path(e.curry.ID, "/edit"), map[string]any{
		"name": "Curry", "ingredients": []string{"400 g chickpeas", "100 g Naturreis", "50 g Naturreis"}, "steps": []string{"Simmer."}, "changes": []string{"Rice."},
	})
	assert.Equal(t, http.StatusConflict, code)
	assert.Equal(t, "error.recipe.duplicate_name", out["message_key"])
}
