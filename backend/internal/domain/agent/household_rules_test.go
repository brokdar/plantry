package agent_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The assistant never places a dish holding an allergen the household's
// chips list or a never item: apply_changes refuses it with the reason and
// saves nothing (the hard rule H5, like the diet).
func TestApplyChanges_RefusesTheHouseholdsAllergensAndNeverItems(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		chips, ingredient, why, whyDE string
		never                         bool
	}{
		"allergen": {chips: `["Erdnüsse"]`, ingredient: "Erdnussbutter", why: "allergy (", whyDE: "bei den Allergien steht: Erdnüsse"},
		"never":    {chips: `[]`, ingredient: "Koriander", why: "never eaten (", whyDE: "das du nie isst", never: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newPlanToolEnv(t)
			p, _ := e.twoDinners()
			dish := e.unusedFood("main")
			leaf := e.insert(`INSERT INTO foods (name, kind, source) VALUES (?, 'leaf', 'manual')`, tc.ingredient)
			e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 50, 'g', 50)`, dish, leaf)
			e.sql(`UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, tc.chips)
			if tc.never {
				e.sql(`INSERT INTO never_items (food_id) VALUES (?)`, leaf)
			}
			ctx, _ := e.chat()
			dump := e.planDump()

			out, _, ch, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(fmt.Sprintf(
				`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d}]}`, p.ID, dish)))
			require.NoError(t, err)
			var res map[string]any
			require.NoError(t, json.Unmarshal(out, &res))
			assert.Equal(t, false, res["saved"], "%v", res)
			why, _ := res["refused"].(string)
			assert.Contains(t, why, tc.why)
			assert.Contains(t, why, tc.ingredient)
			skipped, _ := res["skipped"].([]any)
			require.Len(t, skipped, 1)
			assert.Contains(t, skipped[0].(map[string]any)["why_de"], tc.whyDE)
			assert.Nil(t, ch)
			assert.Equal(t, dump, e.planDump(), "the plan is as it was")
		})
	}
}

// A dish whose known ingredients break the household's diet is refused, also
// when another ingredient's class is unknown (before, that was a warning and
// the change was saved).
func TestApplyChanges_RefusesAKnownDietBreakBesideAnUnknownIngredient(t *testing.T) {
	t.Parallel()
	for dietType, ingredient := range map[string]string{"vegetarian": "Schweineschnitzel", "vegan": "Gouda"} {
		t.Run(dietType, func(t *testing.T) {
			t.Parallel()
			e := newPlanToolEnv(t)
			p, _ := e.twoDinners()
			dish := e.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Teller mit Pommes', 'composed', 'main', 2)`)
			for _, name := range []string{ingredient, "Zorbel"} {
				leaf := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 200, 20, 10, 10)`, name)
				e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 300, 'g', 300)`, dish, leaf)
			}
			e.sql(`UPDATE user_profile SET diet_type = ? WHERE id = 1`, dietType)
			ctx, _ := e.chat()
			dump := e.planDump()

			out, _, ch, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(fmt.Sprintf(
				`{"ops":[{"op":"replace","plate_id":%d,"position":"main","food_id":%d}]}`, p.ID, dish)))
			require.NoError(t, err)
			var res map[string]any
			require.NoError(t, json.Unmarshal(out, &res))
			assert.Equal(t, false, res["saved"], "%v", res)
			why, _ := res["refused"].(string)
			assert.Contains(t, why, "diet")
			assert.Nil(t, ch)
			assert.Equal(t, dump, e.planDump(), "the plan is as it was")
		})
	}
}
