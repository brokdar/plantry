package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/fake"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// A dish with an ingredient only its label can judge for the household's
// allergens (NU2b) looked clean wherever the assistant reads the plan or a
// replacement; find_foods alone named the ingredient.
func TestCheckLabel_NamedWhereTheAssistantReadsDishes(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	require.NoError(t, testsvc.Settings(e.db).Set(context.Background(), "plan.max_cook_occasions_per_day", "3"))
	sausage := e.insert(`INSERT INTO foods (name, kind, source) VALUES ('Bratwurst', 'leaf', 'manual')`)
	p, _ := e.twoDinners()
	planned, spare := p.Components[0].FoodID, e.unusedFood("main")
	for _, dish := range []int64{planned, spare} {
		e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 1, 'g', 1)`, dish, sausage)
	}
	open := []any{map[string]any{"name": "Bratwurst", "allergens": []any{"celery"}}}

	plan := func(input string) map[string]any { return e.mustExec("get_plan", input) }
	alternatives := func() map[string]any {
		return e.mustExec("find_alternatives", fmt.Sprintf(`{"plate_id":%d,"what":"main","limit":10}`, p.ID))
	}
	facts := func() string {
		st, err := testsvc.PlanState(e.db)(e.ctx, window.Window{Start: planStart, End: planStart.AddDate(0, 0, 6)}, planToday)
		require.NoError(t, err)
		return agent.ChatFacts(st)
	}
	silent := func(why string) (texts [3]string) {
		t.Helper()
		for i, v := range []any{plan(`{}`), alternatives(), facts()} {
			raw, err := json.Marshal(v)
			require.NoError(t, err)
			texts[i] = string(raw)
			assert.NotContains(t, texts[i], "check_label", why)
		}
		return texts
	}
	restrict := func(chips string) {
		e.sql(`UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, chips)
	}

	before := silent("the household lists no allergen")
	restrict(`["fish"]`)
	assert.Equal(t, before, silent("nothing on the plan is open for it"))
	restrict(`["Sellerie"]`)

	t.Run("get_plan", func(t *testing.T) {
		got := plan(`{}`)
		require.Len(t, got["check_label"], 1, "the dish once, however many meals eat it")
		dish := got["check_label"].([]any)[0].(map[string]any)
		assert.EqualValues(t, planned, dish["food_id"])
		assert.Equal(t, open, dish["ingredients"])
		assert.Contains(t, got["check_label_note"], "Never call the dish free of it or safe")
		day := e.dayWithout(planned)
		assert.NotContains(t, plan(fmt.Sprintf(`{"from":%q,"to":%q}`, day, day)), "check_label", "only the days asked for")
	})
	t.Run("find_alternatives", func(t *testing.T) {
		alts := alternatives()
		var offered []any
		for _, a := range alts["alternatives"].([]any) {
			a := a.(map[string]any)
			if a["food_id"] == float64(spare) {
				offered = append(offered, a["check_label"])
			} else {
				assert.NotContains(t, a, "check_label", a["name"])
			}
		}
		assert.Equal(t, []any{open}, offered, "the dish with the sausage")
		assert.Contains(t, alts["check_label_note"], "Never call the dish free of it or safe")
	})
	t.Run("plan state of the prompt", func(t *testing.T) {
		text := facts()
		assert.Equal(t, 1, strings.Count(text, " | check_label Bratwurst (celery)\n"), text)
		assert.Contains(t, text, "Never call the dish free of it or safe")

		// Egg is certain in mayonnaise, only soy is open.
		mayo := e.insert(`INSERT INTO foods (name, kind, source) VALUES ('Mayonnaise', 'leaf', 'manual')`)
		e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 1, 'g', 1)`, planned, mayo)
		restrict(`["Ei","Soja"]`)
		assert.Equal(t, 1, strings.Count(facts(), " | check_label Bratwurst (soy), Mayonnaise (soy)\n"), facts())
		e.sql(`DELETE FROM food_components WHERE child_id = ?`, mayo)
		restrict(`["Sellerie"]`)
	})

	e.sql(`INSERT INTO food_allergens (food_id, code, holds) VALUES (?, 'celery', 0)`, sausage)
	silent("the user said the label shows none")
}

// A narrowed get_plan also lists a dish cooked on the days asked for and eaten
// on another one: its session is in the result, no cell of it is.
func TestCheckLabel_NamesADishCookedForAnotherDay(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.sql(`UPDATE user_profile SET dietary_restrictions = '["Sellerie"]' WHERE id = 1`)
	sausage := e.insert(`INSERT INTO foods (name, kind, source) VALUES ('Bratwurst', 'leaf', 'manual')`)
	all := e.mustExec("get_plan", `{}`)
	var dish float64
	var day string
	for _, s := range relMaps(all["batches"]) {
		food := int64(s["food_id"].(float64))
		if free, ok := e.daysWithout(food); ok {
			dish, day = s["food_id"].(float64), free
			e.sql(`UPDATE cook_sessions SET cook_date = ? WHERE id = ?`, day, s["id"])
			break
		}
	}
	require.NotZero(t, dish)
	e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 1, 'g', 1)`, dish, sausage)

	got := e.mustExec("get_plan", fmt.Sprintf(`{"from":%q,"to":%q}`, day, day))
	require.Len(t, got["check_label"], 1)
	assert.Equal(t, dish, got["check_label"].([]any)[0].(map[string]any)["food_id"])
}

// labelledOps checks that exactly the changes that put a new food on the plan
// name the label to check, and returns how many do.
func labelledOps(t *testing.T, changes any) (n int) {
	t.Helper()
	if changes == nil {
		return 0
	}
	for _, c := range relMaps(changes) {
		raw, err := json.Marshal([]any{c["ops"], c["fix"]})
		require.NoError(t, err)
		if !strings.Contains(string(raw), `"food_id"`) {
			assert.NotContains(t, c, "check_label", "it brings no food: %v", c["what"])
			continue
		}
		n++
		assert.Equal(t, []any{map[string]any{"name": "Bratwurst", "allergens": []any{"celery"}}}, c["check_label"], c["what"])
	}
	return n
}

// find_ways tells the model to apply its first way without asking, and
// find_week_ways and regenerate bring dishes too: they name the label as
// find_alternatives does. Every side, and every dish the week does not eat, holds
// the sausage.
func TestCheckLabel_NamedInWaysAndAReplan(t *testing.T) {
	t.Parallel()
	env := func(t *testing.T) *planToolEnv {
		e := relEnv(t)
		sausage := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES ('Bratwurst', 'leaf', 'manual', 300, 20, 1, 10)`)
		e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams)
			SELECT id, ?, 1, 'g', 1 FROM foods WHERE kind = 'composed' AND (role <> 'main' OR id NOT IN (SELECT food_id FROM plate_components))`, sausage)
		return e
	}
	const chips = `UPDATE user_profile SET dietary_restrictions = '["Sellerie"]' WHERE id = 1`

	t.Run("find_ways", func(t *testing.T) {
		t.Parallel()
		e := env(t)
		named := func() (n int) {
			for _, p := range e.draftMeals()[:4] {
				for _, goal := range []string{"lighter", "heartier", "more_protein"} {
					res := e.findWays(fmt.Sprintf(`{"goal":%q,"plate_id":%d}`, goal, p.ID))
					here := labelledOps(t, res["ways"]) + labelledOps(t, res["offer"])
					if n += here; here > 0 {
						assert.Contains(t, res["check_label_note"], "Never call the dish free of it or safe")
					} else {
						assert.NotContains(t, res, "check_label_note")
					}
				}
			}
			return n
		}
		silent, err := json.Marshal(e.findWays(fmt.Sprintf(`{"goal":"lighter","plate_id":%d}`, e.draftMeals()[0].ID)))
		require.NoError(t, err)
		assert.NotContains(t, string(silent), "check_label", "the household lists no allergen")
		e.sql(chips)
		assert.NotZero(t, named(), "a way brought another dish")
	})
	t.Run("find_week_ways", func(t *testing.T) {
		t.Parallel()
		e := relEnv(t)
		// Meals of one dish at its largest portion: only more food lifts a day.
		e.sql(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g, serving_g, shop_section) VALUES ('Vollkornbrot', 'leaf', 'manual', 270, 9, 3, 52, 60, 'bakery')`)
		e.sql(`DELETE FROM plate_components WHERE position = 'side'`)
		e.sql(`UPDATE plate_components SET portions = portions * 1.5`)
		e.sql(`UPDATE cook_sessions SET portions = portions * 1.5`)
		e.sql(`UPDATE user_profile SET kcal_target = 2300, protein_pct = 20, dietary_restrictions = '["Sesam"]' WHERE id = 1`)
		res := e.weekWays()
		levers := relMaps(res["levers"])
		require.NotEmpty(t, levers)
		for _, l := range levers {
			assert.Equal(t, []any{map[string]any{"name": "Vollkornbrot", "allergens": []any{"sesame"}}}, l["check_label"], l["what"])
		}
		assert.Contains(t, res["check_label_note"], "Never call the dish free of it or safe")
	})
	t.Run("regenerate", func(t *testing.T) {
		t.Parallel()
		e := env(t)
		e.sql(chips)
		target, idx := e.sidePlate()
		res := e.mustExec("regenerate", fmt.Sprintf(`{"kind":"side","component_id":%d}`, target.Components[idx].ID))
		after, err := e.plates.Get(context.Background(), target.ID)
		require.NoError(t, err)
		require.NotNil(t, res["check_label"])
		var ids []any
		for _, d := range relMaps(res["check_label"]) {
			ids = append(ids, d["food_id"])
			assert.Equal(t, []any{map[string]any{"name": "Bratwurst", "allergens": []any{"celery"}}}, d["ingredients"])
		}
		assert.Contains(t, ids, float64(after.Components[idx].FoodID), "the new side")
		assert.NotContains(t, ids, float64(after.Components[0].FoodID), "the main holds no sausage")
		assert.Contains(t, res["check_label_note"], "Never call the dish free of it or safe")
	})
}

// A write's reply keeps the label sentence for an ingredient the prompt's plan
// names, with no tool that repeats it.
func TestCheckLabel_ReplyKeepsTheSentenceForADishOfThePlan(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	p, _ := e.freshMain()
	sausage := e.insert(`INSERT INTO foods (name, kind, source) VALUES ('Bratwurst', 'leaf', 'manual')`)
	e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 1, 'g', 1)`, p.Components[0].FoodID, sausage)
	e.sql(`UPDATE user_profile SET dietary_restrictions = '["Sellerie"]' WHERE id = 1`)
	const sentence = "Check the label of the Bratwurst for celery before cooking."
	end := endTurn(fake.ScriptedUsage{})
	end.Message.Content[0].Text = "Done. " + sentence
	script := &fake.Script{Turns: []fake.Turn{
		toolTurn("tu_1", "apply_changes", fmt.Sprintf(`{"ops":[{"op":"set_eaters","plate_id":%d,"eaters":%v}]}`, p.ID, p.Eaters+2)), end,
	}}
	_, err := e.planChat(context.Background(), e.chatOverPlan(fake.NewFromScript(script), sqlite.NewTxRunner(e.db)), "more eaters")
	require.NoError(t, err)
	var reply string
	require.NoError(t, e.db.QueryRow(`SELECT content FROM ai_messages ORDER BY id DESC LIMIT 1`).Scan(&reply))
	assert.Contains(t, reply, sentence)
}

// dayWithout is a day of the week no meal of which eats the food.
func (e *planToolEnv) dayWithout(food int64) string {
	e.t.Helper()
	day, ok := e.daysWithout(food)
	require.True(e.t, ok, "every day eats the food")
	return day
}

func (e *planToolEnv) daysWithout(food int64) (string, bool) {
	e.t.Helper()
	eats := map[string]bool{}
	for _, p := range e.week() {
		for _, c := range p.Components {
			eats[p.DateString()] = eats[p.DateString()] || c.FoodID == food
		}
	}
	for day, does := range eats {
		if !does {
			return day, true
		}
	}
	return "", false
}
