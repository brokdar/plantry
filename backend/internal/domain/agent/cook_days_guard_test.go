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
