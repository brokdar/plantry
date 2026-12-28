package agent_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The household does not cook on Mondays (cook_days 126: every day but
// Monday). apply_changes refuses a meal that would cook on one, as it refuses
// every new hard break; a meal made without heat is saved.
func TestApplyChanges_RefusesACookOnADayWithoutCooking(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	e.sql(`UPDATE user_profile SET cook_days = 126 WHERE id = 1`)
	monday := planStart.AddDate(0, 0, 9) // Mon 16 Nov, an empty day
	dinner := e.slotID("dinner")
	ctx, _ := e.chat()
	before := e.dbCounts()

	out, _, ch, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(fmt.Sprintf(
		`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"portions":1}]}`, monday.Format("2006-01-02"), dinner, e.unusedFood("main"))))
	require.NoError(t, err)
	var res map[string]any
	require.NoError(t, json.Unmarshal(out, &res))
	assert.Equal(t, false, res["saved"], "%v", res["status"])
	why, _ := res["refused"].(string)
	assert.Contains(t, why, "it would create a problem on "+monday.Format("Mon 2 Jan")+": no cooking that day")
	skipped, _ := res["skipped"].([]any)
	require.Len(t, skipped, 1)
	assert.Contains(t, skipped[0].(map[string]any)["why_de"], "an diesem Tag wird nicht gekocht")
	assert.Nil(t, ch, "a refused change is no change")
	assert.Equal(t, before, e.dbCounts())

	salad := e.unusedFood("main")
	e.sql(`UPDATE foods SET no_cook = 1 WHERE id = ?`, salad)
	res = e.mustExec("apply_changes", fmt.Sprintf(
		`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"portions":1}]}`, monday.Format("2006-01-02"), dinner, salad))
	assert.Equal(t, true, res["saved"], "a dish made without heat cooks nothing: %v %v", res["status"], res["refused"])
}

// The week cooks on as many days as plan.max_cook_days_per_week allows:
// apply_changes refuses a meal that would cook on one more.
func TestApplyChanges_RefusesACookBeyondTheWeeksCookingDays(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	monday := planStart.AddDate(0, 0, 9) // Mon 16 Nov, an empty day
	dinner := e.slotID("dinner")
	add := func(day int, food int64) string {
		return fmt.Sprintf(`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"portions":1}]}`, monday.AddDate(0, 0, day).Format("2006-01-02"), dinner, food)
	}
	res := e.mustExec("apply_changes", add(0, e.unusedFood("main")))
	require.Equal(t, true, res["saved"], "%v", res)
	e.sql(`INSERT INTO app_settings (key, value) VALUES ('plan.max_cook_days_per_week', '1')`)
	ctx, _ := e.chat()
	before := e.dbCounts()

	out, _, ch, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(add(1, e.unusedFood("main"))))
	require.NoError(t, err)
	res = nil
	require.NoError(t, json.Unmarshal(out, &res))
	assert.Equal(t, false, res["saved"], "%v", res["status"])
	why, _ := res["refused"].(string)
	assert.Contains(t, why, "too many cooking days this week (2 cooking days, at most 1)")
	skipped, _ := res["skipped"].([]any)
	require.Len(t, skipped, 1)
	assert.Contains(t, skipped[0].(map[string]any)["why_de"], "mehr Kochtage in der Woche als erlaubt (2 Kochtage, höchstens 1)")
	assert.Nil(t, ch, "a refused change is no change")
	assert.Equal(t, before, e.dbCounts())
}

// The dinner takes no batch: apply_changes refuses leftovers there, says why
// and what fits, and saves a dish cooked for the dinner.
func TestApplyChanges_RefusesLeftoversOnAMealWithoutBatches(t *testing.T) {
	t.Parallel()
	e := newPlanToolEnv(t)
	monday := planStart.AddDate(0, 0, 9) // Mon 16 Nov, an empty day
	dinner, food := e.slotID("dinner"), e.unusedFood("main")
	e.sql(`UPDATE time_slots SET takes_batch = 0 WHERE id = ?`, dinner)
	res := e.mustExec("apply_changes", fmt.Sprintf(`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"portions":1}]}`, monday.Format("2006-01-02"), dinner, food))
	require.Equal(t, true, res["saved"], "%v", res)
	var session int64
	require.NoError(t, e.db.QueryRow(`SELECT id FROM cook_sessions WHERE food_id = ? AND cook_date = ?`, food, monday.Format("2006-01-02")).Scan(&session))
	ctx, _ := e.chat()

	out, _, ch, err := e.ts.Execute(ctx, "apply_changes", json.RawMessage(fmt.Sprintf(
		`{"ops":[{"op":"add","date":%q,"slot_id":%d,"food_id":%d,"session_id":%d,"portions":1}]}`, monday.AddDate(0, 0, 1).Format("2006-01-02"), dinner, food, session)))
	require.NoError(t, err)
	res = nil
	require.NoError(t, json.Unmarshal(out, &res))
	assert.Equal(t, false, res["saved"], "%v", res["status"])
	why, _ := res["refused"].(string)
	assert.Contains(t, why, "the setting of this meal does not allow the dish (no leftovers here; a dish made for this meal or without cooking fits)")
	skipped, _ := res["skipped"].([]any)
	require.Len(t, skipped, 1)
	assert.Contains(t, skipped[0].(map[string]any)["why_de"], "die Einstellung dieser Mahlzeit erlaubt das Gericht nicht (hier sind keine Reste erlaubt; ein Gericht, das für diese Mahlzeit")
	assert.Nil(t, ch, "a refused change is no change")
}
