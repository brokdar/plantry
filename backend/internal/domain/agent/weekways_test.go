package agent_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// weekWays runs find_week_ways in a chat turn.
func (e *planToolEnv) weekWays() map[string]any {
	e.t.Helper()
	ctx, _ := e.chat()
	out, _, _, err := e.ts.Execute(ctx, "find_week_ways", json.RawMessage(`{}`))
	require.NoError(e.t, err)
	var res map[string]any
	require.NoError(e.t, json.Unmarshal(out, &res))
	return res
}

func strs(v any) string {
	list, _ := v.([]any)
	parts := make([]string, len(list))
	for i, x := range list {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, " | ")
}

// Lab chats B2, D1, D3, D7: "improve my week" got an open question back. The
// week tool reads the week, finds per day the checked changes that bring it
// closer, and what it returns to apply is exactly what a write then saves:
// nothing new opens and the verdict it promised is the plan's.
func TestFindWeekWays_LeversAreCheckedAndApplyAsPromised(t *testing.T) {
	t.Parallel()
	e := relEnv(t)
	// The fixture's days hold 2250 kcal against a range that ends at 2200, and
	// 150 g of protein: exactly the goal, so every cut would take the week's
	// protein under it and is only offered.
	res := e.weekWays()
	require.Empty(t, res["levers"])
	require.NotEmpty(t, res["needs_a_yes"])
	assert.Contains(t, relMaps(res["needs_a_yes"])[0]["would"], "the week's protein would average")
	assert.Contains(t, res["next"], "change nothing: no checked change keeps every rule")

	// With room in the protein goal (125 g) the same cuts are levers.
	e.sql(`UPDATE user_profile SET protein_pct = 25 WHERE id = 1`)
	res = e.weekWays()
	require.Equal(t, "off", res["verdict"])
	assert.Contains(t, strs(res["now"]), "7 of 7 days are outside their energy range")
	levers := relMaps(res["levers"])
	require.NotEmpty(t, levers, "reach: %v", res["reach"])
	for _, l := range levers {
		assert.NotEmpty(t, l["what"])
		assert.Regexp(t, `the day goes from 2250 to \d+ kcal \(its range is 1800 to 2200 kcal\)`, l["effect"])
		assert.Nil(t, l["would"], "a lever keeps every rule")
		assert.NotRegexp(t, isoDate, fmt.Sprint(l["what"], l["day"], l["effect"]), "dates the way the user reads them")
	}
	assert.Contains(t, res["next"], "call apply_changes once with apply.ops")
	assert.Empty(t, plannerWord.FindAllString(fmt.Sprint(res["next"], res["now"], res["reach"], res["user_options"]), -1), "kitchen words only")

	ops, err := json.Marshal(map[string]any{"ops": res["apply"].(map[string]any)["ops"]})
	require.NoError(t, err)
	ctx, _ := e.chat()
	out, _, _, err := e.ts.Execute(ctx, "apply_changes", ops)
	require.NoError(t, err)
	var got map[string]any
	require.NoError(t, json.Unmarshal(out, &got))
	require.Equal(t, true, got["saved"], "%s", out)
	assert.Nil(t, got["skipped"])
	assert.Empty(t, got["after"].(map[string]any)["issues"].(map[string]any)["new"], "the levers open nothing")

	again := e.weekWays()
	assert.Equal(t, res["verdict_after"], again["verdict"], "the promised verdict is the plan's")
	assert.Less(t, len(strs(again["now"])), len(strs(res["now"])), "fewer days are off: %v", again["now"])
}

// Lab chats D5, D6, D8: nothing told the model that the goal is out of reach.
// With a protein goal the library cannot meet, the result says how far the
// checked changes get, that the goal is not reached, and what the user can do.
func TestFindWeekWays_SaysWhatStaysOutOfReach(t *testing.T) {
	t.Parallel()
	e := relEnv(t)
	// Days in range (2250 of 2250 kcal) with 150 g of protein against 309 g.
	e.sql(`UPDATE user_profile SET kcal_target = 2250, protein_pct = 55 WHERE id = 1`)
	res := e.weekWays()
	require.Equal(t, "off", res["verdict"])
	assert.Contains(t, strs(res["now"]), "the week's protein averages 150 g a day; the goal is 309.4 g")
	reach := strs(res["reach"])
	assert.Regexp(t, `the week's protein gets from 150 to about [\d.]+ g a day; the goal is 309\.4 g: not reached with the dishes in the library|no checked change that keeps your rules moves this: the week's protein averages 150 g a day`, reach)
	assert.Contains(t, strs(res["user_options"]), "set a lower protein goal in Settings")
	assert.Contains(t, strs(res["user_options"]), "add recipes with more protein")
	next := fmt.Sprint(res["next"])
	if len(relMaps(res["levers"])) > 0 {
		assert.Contains(t, next, "Say what stays out of reach with its numbers")
		assert.NotEqual(t, "fits", res["verdict_after"])
	} else {
		assert.Contains(t, next, "change nothing")
	}
	// Bounded: at most four days are tried per figure.
	assert.LessOrEqual(t, len(relMaps(res["levers"])), 8)
	// No lever takes a week figure out of its range: what would is only offered.
	if res["needs_a_yes"] != nil {
		for _, h := range relMaps(res["needs_a_yes"]) {
			assert.NotEmpty(t, h["would"])
		}
		assert.Contains(t, next, "only when the user says yes")
	}
}

// A week whose calories and macros are inside their ranges has no lever and
// says so.
func TestFindWeekWays_AWeekThatFitsChangesNothing(t *testing.T) {
	t.Parallel()
	e := relEnv(t)
	e.sql(`UPDATE foods SET protein_100g = 15, fat_100g = 10, carbs_100g = 37.5 WHERE name = 'Kichererbsen'`)
	e.sql(`UPDATE user_profile SET kcal_target = 2250, protein_pct = 20, fat_pct = 30, carbs_pct = 50 WHERE id = 1`)
	res := e.weekWays()
	require.Equal(t, "fits", res["verdict"], "now: %v", res["now"])
	assert.Empty(t, res["levers"])
	assert.Empty(t, res["now"])
	assert.Nil(t, res["apply"])
	assert.Nil(t, res["user_options"])
	assert.Contains(t, res["next"], "inside their ranges")
	assert.Contains(t, res["week"], "the week averages 2250 kcal a day; its range is 2138 to 2363 kcal; the week's protein averages 112.5 g a day; the goal is 112.5 g")

	// Lab chat B2: a week that fits with a rule of another kind open says that
	// too, so "improve my week" is not answered with "all fine".
	assert.Nil(t, res["also_open"])
	// A batch that is eaten more than it is cooked.
	e.sql(`UPDATE cook_sessions SET portions = portions - 0.5 WHERE id = (SELECT MIN(id) FROM cook_sessions)`)
	res = e.weekWays()
	require.Equal(t, "fits", res["verdict"])
	require.NotEmpty(t, res["also_open"], "%v", res)
	assert.LessOrEqual(t, len(res["also_open"].([]any)), 3)
	assert.Contains(t, res["next"], "also_open is what else is open in the plan: name it")
}
