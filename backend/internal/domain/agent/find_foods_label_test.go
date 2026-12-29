package agent_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Every chat request carries the description: check_label took the place of what
// the schema says already.
func TestFindFoods_DescriptionStaysShort(t *testing.T) {
	t.Parallel()
	tool, ok := describe(newPlanToolEnv(t).ts, "find_foods")
	require.True(t, ok)
	assert.LessOrEqual(t, len(tool.Description), 2004)
	assert.Contains(t, tool.Description, "Never call the food free of it or safe")
}

// "Is this safe for us?" is answered from find_foods: it names the ingredients
// that may hold one of the household's allergens, in a list search too, until
// the user has said what the label shows.
func TestFindFoods_NamesWhatOnlyTheLabelTells(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	dish := e.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Wurstpfanne', 'composed', 'main', 2)`)
	leaf := map[string]int64{}
	for _, name := range []string{"Bratwurst", "Reis"} {
		leaf[name] = e.insert(`INSERT INTO foods (name, kind, source) VALUES (?, 'leaf', 'manual')`, name)
		e.sql(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 100, 'g', 100)`, dish, leaf[name])
	}
	ctx, _ := e.chat()
	labels := func(input string) []any {
		out, _, _, err := e.ts.Execute(ctx, "find_foods", json.RawMessage(input))
		require.NoError(t, err)
		var res struct{ Items []map[string]any }
		require.NoError(t, json.Unmarshal(out, &res))
		got := []any{}
		for _, it := range res.Items {
			got = append(got, it["check_label"])
		}
		return got
	}
	one := fmt.Sprintf(`{"ids":[%d]}`, dish)
	assert.Equal(t, []any{nil}, labels(one), "the household lists no allergen")

	e.sql(`UPDATE user_profile SET dietary_restrictions = '["Sellerie"]' WHERE id = 1`)
	want := []any{map[string]any{"name": "Bratwurst", "allergens": []any{"celery"}}}
	assert.Equal(t, []any{want}, labels(one))
	assert.Equal(t, []any{want, nil, want}, labels(fmt.Sprintf(`{"ids":[%d,%d,%d]}`, leaf["Bratwurst"], dish, leaf["Reis"])))

	e.sql(`INSERT INTO food_allergens (food_id, code, holds) VALUES (?, 'celery', 0)`, leaf["Bratwurst"])
	assert.Equal(t, []any{nil}, labels(one))
}
