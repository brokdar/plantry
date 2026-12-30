package agent_test

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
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
	testhelper.Slow(t, "searches and checks many plan changes; one goroutine, nothing for -race to find")
	t.Parallel()
	e := relEnv(t)
	// The fixture's days hold 2250 kcal against a range that ends at 2200, and
	// 150 g of protein. For someone of 150 kg from age 65 that is the reference
	// value (1.0 g per kg), which the week needs all of, so every cut would
	// take the week's protein under it and is only offered.
	e.sql(`UPDATE user_profile SET weight_kg = 150, birth_year = 1950 WHERE id = 1`)
	res := e.weekWays()
	require.Empty(t, res["levers"])
	require.NotEmpty(t, res["needs_a_yes"])
	assert.Contains(t, relMaps(res["needs_a_yes"])[0]["would"], "the week's protein would average")
	assert.Contains(t, res["next"], "change nothing: no checked change keeps every rule")

	// With room in the protein goal (125 g) the same cuts are levers.
	e.sql(`UPDATE user_profile SET weight_kg = 125 WHERE id = 1`)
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
	assert.Equal(t, res["week_after"], again["week"], "and so are the promised week figures")
	assert.NotEqual(t, res["week"], again["week"])
	assert.Less(t, len(strs(again["now"])), len(strs(res["now"])), "fewer days are off: %v", again["now"])
}

// Lab chats D5, D6, D8: nothing told the model that the goal is out of reach.
// With a protein goal the library cannot meet, the result says how far the
// checked changes get, that the goal is not reached, and what the user can do.
func TestFindWeekWays_SaysWhatStaysOutOfReach(t *testing.T) {
	testhelper.Slow(t, "searches and checks many plan changes; one goroutine, nothing for -race to find")
	t.Parallel()
	e := relEnv(t)
	// Days in range (2250 of 2250 kcal) with 150 g of protein against 309 g.
	e.sql(`UPDATE user_profile SET kcal_target = 2250, protein_pct = 55 WHERE id = 1`)
	res := e.weekWays()
	require.Equal(t, "off", res["verdict"])
	assert.Contains(t, strs(res["now"]), "the week's protein averages 150 g a day; the goal is 309.4 g")
	reach := strs(res["reach"])
	assert.Regexp(t, `the week's protein gets from 150 to about [\d.]+ g a day; the goal is 309\.4 g: not reached with the dishes in the library`, reach)
	// Lab chat D3: "0 days stay outside their energy range" was told as the
	// week's energy being out of range; only what stays off is counted.
	assert.Regexp(t, `after the levers \d days? stays? low on protein \(`, reach)
	assert.NotContains(t, reach, "energy range")
	assert.Contains(t, res["week"], "the week averages 2250 kcal a day; its range is 2138 to 2363 kcal (fits); the week's protein averages 150 g a day; the goal is 309.4 g (off)")
	assert.Contains(t, strs(res["user_options"]), "set a lower protein goal in Settings")
	assert.Contains(t, strs(res["user_options"]), "add recipes with more protein")
	// A bigger portion raises the protein on some days, until the week's energy
	// has no room left: at most four days are tried.
	levers := relMaps(res["levers"])
	require.NotEmpty(t, levers)
	assert.LessOrEqual(t, len(levers), 4)
	assert.Regexp(t, `protein goes from 150 to 1\d\d g that day \(at least 278\.4 g is the goal\), energy from 2250 to \d+ kcal`, levers[0]["effect"])
	assert.Equal(t, "off", res["verdict_after"])
	next := fmt.Sprint(res["next"])
	assert.Contains(t, next, "Say what stays out of reach with its numbers")
	// What would take the week's energy out of its range is only offered, with
	// the week as it would be after the levers and that change.
	held := relMaps(res["needs_a_yes"])
	require.NotEmpty(t, held)
	assert.Regexp(t, `the week would average \d+ kcal a day, above its range of 2138 to 2363 kcal`, held[0]["would"])
	assert.Contains(t, next, "only when the user says yes")

	// The held change on top of the levers gives the week it promised.
	ops, err := json.Marshal(map[string]any{"dry_run": true, "ops": append(res["apply"].(map[string]any)["ops"].([]any), held[0]["ops"].([]any)...)})
	require.NoError(t, err)
	ctx, _ := e.chat()
	out, _, _, err := e.ts.Execute(ctx, "apply_changes", ops)
	require.NoError(t, err)
	said := regexp.MustCompile(`average (\d+) kcal`).FindStringSubmatch(fmt.Sprint(held[0]["would"]))
	require.Len(t, said, 2)
	assert.Contains(t, string(out), `"avg_kcal":`+said[1], "the week the held change was told with")
}

// A week not judged as a whole is never told as inside its ranges: six days
// that fit and one with an empty dinner, then no day judged at all.
func TestFindWeekWays_AWeekNotJudgedSaysWhichDaysAndChangesNothing(t *testing.T) {
	t.Parallel()
	e := relEnv(t)
	e.sql(`UPDATE foods SET protein_100g = 15, fat_100g = 10, carbs_100g = 37.5 WHERE name = 'Kichererbsen'`)
	e.sql(`UPDATE user_profile SET kcal_target = 2250, protein_pct = 20, fat_pct = 30, carbs_pct = 50 WHERE id = 1`)
	dinner := e.slotID("dinner")
	e.sql(fmt.Sprintf(`DELETE FROM plates WHERE slot_id = %d AND date = (SELECT MAX(date) FROM plates WHERE slot_id = %d)`, dinner, dinner))
	res := e.weekWays()
	require.Equal(t, "unjudged", res["verdict"], "now: %v", res["now"])
	assert.Empty(t, res["levers"])
	assert.Nil(t, res["apply"])
	assert.NotContains(t, res["next"], "inside their ranges")
	assert.Contains(t, res["next"], "change nothing: the week's calories and macros are not judged as a whole")
	require.Len(t, res["unjudged"], 1)
	assert.Contains(t, strs(res["unjudged"]), ": a planned meal is still empty")
	assert.NotRegexp(t, isoDate, strs(res["unjudged"]), "days the way the user reads them")

	e.sql(fmt.Sprintf(`DELETE FROM plates WHERE slot_id = %d`, dinner))
	res = e.weekWays()
	assert.Equal(t, "change nothing: the week's calories and macros are not judged as a whole, so never say they fit or are off. Say which days are not judged and why (unjudged), and that the week can be judged once their meals are planned and their foods have nutrition data", res["next"])
	assert.Len(t, res["unjudged"], 7)
	assert.Empty(t, res["levers"])
}

// Without a calorie goal no day is judged, and none is told as having an
// empty meal: the week tool says there is no goal.
func TestFindWeekWays_NoCalorieGoalIsNoEmptyMeal(t *testing.T) {
	t.Parallel()
	e := relEnv(t)
	e.sql(`UPDATE user_profile SET kcal_target = NULL WHERE id = 1`)
	res := e.weekWays()
	assert.Equal(t, "change nothing: the plan has no calorie goal or no complete day to judge, say so", res["next"])
	assert.Nil(t, res["unjudged"])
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
	assert.Contains(t, res["week"], "the week averages 2250 kcal a day; its range is 2138 to 2363 kcal (fits); the week's protein averages 112.5 g a day; the goal is 112.5 g (fits)")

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
