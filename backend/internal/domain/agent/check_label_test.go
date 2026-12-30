package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
		assert.Equal(t, 1, strings.Count(text, " | check_label Bratwurst\n"), text)
		assert.Contains(t, text, "Never call the dish free of it or safe")
	})

	e.sql(`INSERT INTO food_allergens (food_id, code, holds) VALUES (?, 'celery', 0)`, sausage)
	silent("the user said the label shows none")
}

// dayWithout is a day of the week no meal of which eats the food.
func (e *planToolEnv) dayWithout(food int64) string {
	e.t.Helper()
	eats := map[string]bool{}
	for _, p := range e.week() {
		for _, c := range p.Components {
			eats[p.DateString()] = eats[p.DateString()] || c.FoodID == food
		}
	}
	for day, does := range eats {
		if !does {
			return day
		}
	}
	require.Fail(e.t, "every day eats the food")
	return ""
}
