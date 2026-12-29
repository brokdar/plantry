package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// zanderEnv is the fixture week with a rule against zander on one weekday, a
// dish and a side of it, and the dish planned a day later, where no rule is.
type zanderEnv struct {
	*planToolEnv
	ruled, other plate.Plate // the dinners of the rule's day and of the day after
	dish, side   int64
}

func newZanderEnv(t *testing.T) zanderEnv {
	t.Helper()
	z := zanderEnv{planToolEnv: newPlanToolEnv(t)}
	z.ruled, z.other = z.twoDinners()
	fish := z.insert(`INSERT INTO foods (name, kind, source) VALUES ('Zanderfilet', 'leaf', 'manual')`)
	of := func(name, role string) int64 {
		id := z.insert(`INSERT INTO foods (name, kind, role, reference_portions, freezable) VALUES (?, 'composed', ?, 4, 1)`, name, role)
		z.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 600, 'g', 600)`, id, fish)
		return id
	}
	z.dish, z.side = of("Zander mit Dill", "main"), of("Zandersalat", "side_veg")
	z.mustExec("apply_changes", fmt.Sprintf(`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d}]}`, z.other.ID, z.dish))
	require.NoError(t, testsvc.FoodRules(z.db).Replace(context.Background(), []foodrule.Rule{
		{Weekdays: []string{strings.ToLower(z.ruled.Date.Format("Mon"))}, Food: "Zander"},
		{Want: true, Food: "vegetarian", SlotID: z.slotID("lunch"), Weekdays: []string{"mon"}},
	}))
	return z
}

// Every way the assistant puts a food on the plan is refused where a standing
// rule keeps it off, with the rule in words, and saves nothing.
func TestFoodRules_EveryWriteToolRefuses(t *testing.T) {
	t.Parallel()
	for name, input := range map[string]func(z zanderEnv, empty int64) (tool, in string){
		"replace": func(z zanderEnv, _ int64) (string, string) {
			return "apply_changes", fmt.Sprintf(`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d}]}`, z.ruled.ID, z.dish)
		},
		"add a side": func(z zanderEnv, _ int64) (string, string) {
			return "apply_changes", fmt.Sprintf(`{"ops":[{"op":"add","plate_id":%d,"food_id":%d,"portions":1,"position":"side"}]}`, z.ruled.ID, z.side)
		},
		"add a meal": func(z zanderEnv, empty int64) (string, string) {
			return "apply_changes", fmt.Sprintf(`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"portions":1}]}`, z.ruled.DateString(), empty, z.dish)
		},
		"copy": func(z zanderEnv, empty int64) (string, string) {
			return "apply_changes", fmt.Sprintf(`{"ops":[{"op":"copy","plate_id":%d,"to":[%s],"as":"fresh"}]}`, z.other.ID, cellJSON(z.ruled.DateString(), empty))
		},
		"move": func(z zanderEnv, empty int64) (string, string) {
			return "apply_changes", fmt.Sprintf(`{"ops":[{"op":"move","plate_id":%d,"to":%s}]}`, z.other.ID, cellJSON(z.ruled.DateString(), empty))
		},
		"routine": func(z zanderEnv, empty int64) (string, string) {
			return "apply_preset", applyPresetJSON(z.routine("Fischtag", empty, z.dish, 0), z.ruled.DateString())
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			z := newZanderEnv(t)
			tool, in := input(z, z.emptyOtherSlot(z.ruled))
			ctx, _ := z.chat()
			dump := z.planDump()

			out, _, ch, err := z.ts.Execute(ctx, tool, json.RawMessage(in))
			require.NoError(t, err)
			var res map[string]any
			require.NoError(t, json.Unmarshal(out, &res))
			assert.Equal(t, false, res["saved"], "%v", res)
			day := z.ruled.Date.Format("Mon")
			assert.Contains(t, res["refused"], fmt.Sprintf(`no "Zander" (%s)`, day))
			skipped, _ := res["skipped"].([]any)
			require.Len(t, skipped, 1)
			assert.Contains(t, skipped[0].(map[string]any)["why_de"], "ohne „Zander“ (")
			assert.Nil(t, ch)
			assert.Equal(t, dump, z.planDump(), "the plan is as it was")
		})
	}
}

// The assistant's own re-plan of the day keeps the rule, find_alternatives does
// not offer the dish, and get_plan names the rules.
func TestFoodRules_ReplanOffersAndGetPlan(t *testing.T) {
	t.Parallel()
	z := newZanderEnv(t)
	day := z.ruled.Date.Format("Mon")
	assert.Equal(t, []any{fmt.Sprintf(`no "Zander" (%s)`, day), "wanted: vegetarian (lunch, Mon)"}, z.mustExec("get_plan", `{}`)["food_rules"])

	found, err := json.Marshal(z.mustExec("find_alternatives", fmt.Sprintf(`{"what":"main","plate_id":%d}`, z.ruled.ID)))
	require.NoError(t, err)
	assert.NotContains(t, string(found), "Zander mit Dill")

	z.mustExec("regenerate", fmt.Sprintf(`{"kind":"day","date":%q}`, z.ruled.DateString()))
	for _, p := range z.week() {
		if p.DateString() != z.ruled.DateString() {
			continue
		}
		for _, c := range p.Components {
			assert.NotContains(t, []int64{z.dish, z.side}, c.FoodID)
		}
	}
}

// A dish the user put against the rule by hand is an issue of get_plan with the
// rule and the food in words.
func TestFoodRules_GetPlanNamesTheBreak(t *testing.T) {
	t.Parallel()
	z := newZanderEnv(t)
	z.sql(`UPDATE plate_components SET food_id = ? WHERE id = ?`, z.dish, z.ruled.Components[0].ID)
	issues := z.mustExec("get_plan", `{}`)["issues"].([]any)
	require.Len(t, issues, 1)
	is := issues[0].(map[string]any)
	assert.Equal(t, "A meal holds a food the user's own food rule never wants there.", is["message"])
	params := is["params"].(map[string]any)
	assert.Equal(t, fmt.Sprintf(`no "Zander" (%s)`, z.ruled.Date.Format("Mon")), params["food_rule"])
	assert.Equal(t, "Zander mit Dill", params["name"])
}
