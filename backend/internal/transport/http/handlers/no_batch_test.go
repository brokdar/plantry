package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The dinner takes no batch (time_slots.takes_batch): leftovers copied to it
// break H2 no_batch_meal in the edit response and on the board, and Keep
// accepts them; the lunch still eats the same batch.
func TestPlates_LeftoversOnAMealWithoutBatchesAreReportedAndKeepable(t *testing.T) {
	a := newEditAPI(t)
	a.exec(`UPDATE time_slots SET takes_batch = 0 WHERE id = ?`, a.dinner)
	a.exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
	tuePlate, _ := a.plateOn(tue, a.dinner, a.soup)
	require.Empty(t, a.boardIssues(), "cooked for itself")
	leftover := func(slot int64) map[string]any {
		code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", tuePlate),
			fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, wedDay, slot))
		require.Equal(t, http.StatusCreated, code, body)
		return body
	}
	fresh, _ := issuesOf(t, leftover(a.lunch))
	assert.Empty(t, fresh)

	body := leftover(a.dinner)
	fresh, worse := issuesOf(t, body)
	require.Len(t, fresh, 1, "%v", fresh)
	is := fresh[0]
	assert.Equal(t, "H2", is["rule"])
	assert.Equal(t, "no_batch_meal", is["code"])
	assert.Equal(t, wedDay, is["date"])
	assert.EqualValues(t, a.dinner, is["slot_id"])
	assert.EqualValues(t, body["plates"].([]any)[0].(map[string]any)["id"], is["plate_id"])
	assert.Equal(t, map[string]any{"food_id": float64(a.soup)}, is["params"])
	assert.Empty(t, worse)
	require.Len(t, a.boardIssues(), 1)
	verdict, _ := a.planVerdict()
	assert.EqualValues(t, 1, verdict["breaks"])

	code, resp := a.accept("accept", is)
	require.Equal(t, http.StatusOK, code, resp)
	board := a.boardIssues()
	require.Len(t, board, 1)
	assert.Equal(t, true, board[0].(map[string]any)["accepted"], "Keep stores it")
	verdict, _ = a.planVerdict()
	assert.EqualValues(t, 0, verdict["breaks"])
	assert.EqualValues(t, 1, verdict["breaks_kept"])

	a.exec(`UPDATE time_slots SET takes_batch = 1 WHERE id = ?`, a.dinner)
	assert.Empty(t, a.boardIssues(), "the setting alone makes it a break")
}

// A breakfast that takes no batch holds no lunch or dinner dish, a fresh one
// neither: the list blocks it with the reason the replace reports.
func TestAlternatives_ADinnerDishForABreakfastWithoutBatchesIsBlocked(t *testing.T) {
	a := newEditAPI(t)
	a.exec(`UPDATE time_slots SET takes_batch = 0, kind = 'light' WHERE id = ?`, a.breakfast)
	plate, _ := a.plateOn(tue, a.breakfast, a.soup)
	require.Len(t, a.boardIssues(), 1)
	a.exec(`UPDATE foods SET role = 'standalone' WHERE id = ?`, a.soup)
	require.Empty(t, a.boardIssues(), "a breakfast recipe is fine")

	_, blocked := a.blockedDishes(plate, tue)
	curry := blocked[a.curry]
	require.NotNil(t, curry, "Curry is listed as blocked: %v", blocked)
	breaks := curry["breaks"].([]any)
	require.Len(t, breaks, 1, "%v", breaks)
	assert.Equal(t, "no_batch_meal", breaks[0].(map[string]any)["code"])

	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace?today=%s", plate, tue),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.curry))
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	assert.Equal(t, hardOf(fresh), breaks, "predicted new issues == issues.new of the replace")
	assert.Equal(t, map[string]any{"food_id": float64(a.curry), "context": "light"}, fresh[0]["params"])
}
