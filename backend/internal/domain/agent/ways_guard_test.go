package agent_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// findWays runs find_ways in a chat turn and returns its result.
func (e *planToolEnv) findWays(input string) map[string]any {
	e.t.Helper()
	ctx, _ := e.chat()
	out, _, _, err := e.ts.Execute(ctx, "find_ways", json.RawMessage(input))
	require.NoError(e.t, err)
	var res map[string]any
	require.NoError(e.t, json.Unmarshal(out, &res))
	return res
}

// Lab chat C3: a day under its energy minimum got "apply ways[0] now" for a
// lighter dinner (1191 to 1129 kcal, minimum 1500). Such a day takes no way and
// no offer that lowers it, and the result says why with both numbers.
func TestFindWays_NothingLighterOnADayUnderItsMinimum(t *testing.T) {
	testhelper.Slow(t, "searches and checks many plan changes; one goroutine, nothing for -race to find")
	t.Parallel()
	e := relEnv(t)
	// The fixture's days hold about 2250 kcal: a target of 3100 puts the minimum
	// (75%) at 2325.
	e.sql(`UPDATE user_profile SET kcal_target = 3100 WHERE id = 1`)
	p := e.draftMeals()[0]
	for _, in := range []string{
		fmt.Sprintf(`{"goal":"lighter","plate_id":%d}`, p.ID),
		fmt.Sprintf(`{"goal":"lower_day","date":%q}`, p.DateString()),
	} {
		res := e.findWays(in)
		before, floor := res["before"].(map[string]any)["day_kcal"].(float64), res["minimum_kcal"].(float64)
		require.Less(t, before, floor, "the fixture day is under its minimum")
		assert.Empty(t, res["ways"], in)
		if res["offer"] != nil {
			for _, o := range relMaps(res["offer"]) {
				assert.GreaterOrEqual(t, o["after"].(map[string]any)["day_kcal"].(float64), before-0.5, "%s: an offer never lowers the day", in)
			}
			continue
		}
		assert.Contains(t, res["empty_reason"], "nothing lighter is offered", in)
		assert.Contains(t, res["empty_reason"], fmt.Sprintf("minimum of %.0f kcal", floor), in)
		assert.Contains(t, res["next"], "change nothing", in)
		assert.NotContains(t, res["next"], "apply ways[0]", in)
	}
}

// Lab chat D6: more protein was applied with "its new warnings do not block"
// and took the week's energy out of its range (105% to 107%). Protein ranks
// under the week's energy (spec 2.5): such a way is never a way to apply, the
// first one is the offer and the result says what the week would do.
func TestFindWays_MoreProteinNeverTakesTheWeekOutOfItsRange(t *testing.T) {
	t.Parallel()
	e := relEnv(t)
	// Days of about 2250 kcal: a target of 2150 puts them inside their range
	// (1935 to 2365) and the week just under its top (2258).
	// A quarter portion more of a main adds 15 g of protein for 113 kcal.
	e.sql(`UPDATE foods SET protein_100g = 40 WHERE name = 'Kichererbsen'`)
	e.sql(`UPDATE user_profile SET kcal_target = 2150 WHERE id = 1`)
	p := e.draftMeals()[0]
	res := e.findWays(fmt.Sprintf(`{"goal":"more_protein","plate_id":%d}`, p.ID))
	require.Empty(t, res["ways"], "every protein way adds energy the week has no room for: %v", res["ways"])
	require.NotNil(t, res["offer"], "%v", res["empty_reason"])
	offer := relMaps(res["offer"])
	require.Len(t, offer, 1)
	would, _ := offer[0]["takes_week_out_of_range"].(string)
	assert.Contains(t, would, "the week would average")
	assert.Contains(t, would, "above its range of")
	assert.Contains(t, res["empty_reason"], would)
	assert.Equal(t, would, res["week_reason"].(map[string]any)["en"])
	assert.Contains(t, res["week_reason"].(map[string]any)["de"], "die Woche läge im Schnitt bei")
	assert.Contains(t, res["next"], "change nothing")
	assert.Contains(t, res["next"], "only when the user says yes")
	assert.NotContains(t, res["next"], "apply ways[0]")

	// With room in the week the same request has a way to apply.
	e.sql(`UPDATE user_profile SET kcal_target = 2300 WHERE id = 1`)
	res = e.findWays(fmt.Sprintf(`{"goal":"more_protein","plate_id":%d}`, p.ID))
	require.NotEmpty(t, res["ways"], "%v", res["empty_reason"])
	for _, w := range relMaps(res["ways"]) {
		assert.Nil(t, w["takes_week_out_of_range"])
	}
	assert.Contains(t, res["next"], "apply ways[0] now")
}
