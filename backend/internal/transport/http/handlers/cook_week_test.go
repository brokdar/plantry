package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// At most two cooking days a week (plan.max_cook_days_per_week): Sunday and
// Tuesday cook, a third day breaks H2 too_many_cook_days.
func (a *editAPI) twoCookDays() (tuePlate int64) {
	a.t.Helper()
	a.exec(`INSERT INTO app_settings (key, value) VALUES ('plan.max_cook_days_per_week', '2')`)
	a.plateOn(sun, a.dinner, a.chili)
	tuePlate, _ = a.plateOn(tue, a.dinner, a.soup)
	require.Empty(a.t, a.boardIssues())
	return tuePlate
}

const wedDay = "2030-01-09"

func TestPlates_ACookOnADayBeyondTheWeeksLimitIsReportedAndKeepable(t *testing.T) {
	a := newEditAPI(t)
	a.twoCookDays()
	a.exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, wedDay, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	require.Len(t, fresh, 1, "%v", fresh)
	is := fresh[0]
	assert.Equal(t, "H2", is["rule"])
	assert.Equal(t, "too_many_cook_days", is["code"])
	assert.Equal(t, wedDay, is["date"])
	assert.EqualValues(t, body["id"], is["plate_id"])
	assert.Equal(t, map[string]any{"food_id": float64(a.chili), "days": 3.0, "limit": 2.0}, is["params"])
	assert.Empty(t, worse)

	board := a.boardIssues()
	require.Len(t, board, 1, "%v", board)
	verdict, _ := a.planVerdict()
	assert.EqualValues(t, 1, verdict["breaks"])

	code, body = a.accept("accept", is)
	require.Equal(t, http.StatusOK, code, body)
	board = a.boardIssues()
	require.Len(t, board, 1)
	assert.Equal(t, true, board[0].(map[string]any)["accepted"], "Keep stores it")
	verdict, _ = a.planVerdict()
	assert.EqualValues(t, 0, verdict["breaks"])
	assert.EqualValues(t, 1, verdict["breaks_kept"])
}

// Wednesday eats Tuesday's leftovers. A fresh dish there would be a third
// cooking day: the list blocks it with the reason the replace reports.
func TestAlternatives_ACookOnADayBeyondTheWeeksLimitIsBlocked(t *testing.T) {
	a := newEditAPI(t)
	tuePlate := a.twoCookDays()
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", tuePlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, wedDay, a.dinner))
	require.Equal(t, http.StatusCreated, code, body)
	left := int64(body["plates"].([]any)[0].(map[string]any)["id"].(float64))
	require.Empty(t, a.boardIssues())

	_, blocked := a.blockedDishes(left, wedDay)
	curry := blocked[a.curry]
	require.NotNil(t, curry, "Curry is listed as blocked: %v", blocked)
	breaks := curry["breaks"].([]any)
	require.Len(t, breaks, 1, "%v", breaks)
	assert.Equal(t, "too_many_cook_days", breaks[0].(map[string]any)["code"])

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace?today=%s", left, wedDay),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.curry))
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	assert.Equal(t, hardOf(fresh), breaks, "predicted new issues == issues.new of the replace")
}
