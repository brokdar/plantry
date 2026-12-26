package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// boardSoft are the hints GET /api/plan shows for the test's week.
func (a *editAPI) boardSoft() []any {
	a.t.Helper()
	code, body := a.do(http.MethodGet, "/api/plan?start=2030-01-05", "")
	require.Equal(a.t, http.StatusOK, code, body)
	return body["soft"].([]any)
}

func (a *editAPI) exec(q string, args ...any) {
	a.t.Helper()
	_, err := a.db.Exec(q, args...)
	require.NoError(a.t, err)
}

// A dish added by hand whose preparation takes longer than the day's kitchen
// minutes is reported by the write and shown on the board (S11); how it is
// counted follows the kitchen's choice, and a dish inside the minutes says
// nothing. Mon 2030-01-07 is a weekday: 30 minutes by default.
func TestEditIssues_AddOverTheKitchenMinutes(t *testing.T) {
	a := newEditAPI(t)
	a.exec(`UPDATE foods SET prep_minutes = 40, cook_minutes = 20 WHERE id = ?`, a.soup)
	a.exec(`UPDATE foods SET prep_minutes = 10, cook_minutes = 45 WHERE id = ?`, a.curry)

	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, tue, a.dinner, a.curry))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "10 minutes of preparation fit; the 45 in the oven do not count")
	assert.Empty(t, worse)

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse = issuesOf(t, body)
	assert.Empty(t, worse)
	want := map[string]any{
		"rule": "S11", "code": "kitchen_minutes_exceeded", "severity": "soft", "date": mon,
		"params": map[string]any{"minutes": float64(40), "max": float64(30), "count": "preparation", "slot_id": float64(a.dinner)},
	}
	require.Len(t, fresh, 1, "%v", fresh)
	assert.Equal(t, want, fresh[0])
	want["accepted"] = false
	assert.Equal(t, []any{want}, a.boardSoft(), "the board shows the same hint")
	assert.Empty(t, a.boardIssues(), "it is no hard issue")

	// Counting preparation and cooking, both days are over.
	a.exec(`UPDATE user_profile SET minutes_count = 'total' WHERE id = 1`)
	soft := a.boardSoft()
	require.Len(t, soft, 2)
	monHint, tueHint := soft[0].(map[string]any), soft[1].(map[string]any)
	assert.Equal(t, mon, monHint["date"])
	assert.Equal(t, map[string]any{"minutes": float64(60), "max": float64(30), "count": "total", "slot_id": float64(a.dinner)}, monHint["params"])
	assert.Equal(t, tue, tueHint["date"])
	assert.InDelta(t, 55, tueHint["params"].(map[string]any)["minutes"], 1e-9)
}

// Keep on the hint: the day stays kept until it takes ten more minutes.
func TestPlanAccept_KeptKitchenMinutesAskAgainWhenWorse(t *testing.T) {
	a := newEditAPI(t)
	a.exec(`UPDATE foods SET prep_minutes = 40, cook_minutes = 20 WHERE id = ?`, a.soup)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(t, body)
	require.Len(t, fresh, 1)

	hint := func() map[string]any {
		soft := a.boardSoft()
		require.Len(t, soft, 1)
		return soft[0].(map[string]any)
	}
	assert.Equal(t, false, hint()["accepted"])
	code, body = a.accept("accept", fresh[0])
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, true, hint()["accepted"])

	a.exec(`UPDATE foods SET prep_minutes = 45 WHERE id = ?`, a.soup)
	assert.Equal(t, true, hint()["accepted"], "five more minutes are the same break")
	a.exec(`UPDATE foods SET prep_minutes = 50 WHERE id = ?`, a.soup)
	assert.Equal(t, false, hint()["accepted"], "ten more ask again")
}
