package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The household cooks on Wednesday and Sunday only (cook_days 68 = bits 2 and
// 6). A meal cooked on Tuesday breaks H2 no_cooking_day; leftovers of a
// Sunday batch and a dish made without heat do not.

func (a *editAPI) cookWedSun() {
	a.t.Helper()
	a.exec(`UPDATE user_profile SET cook_days = 68 WHERE id = 1`)
}

// requireNoCookingDay requires list to be exactly one no_cooking_day for the
// food at the cell.
func requireNoCookingDay(t *testing.T, list []map[string]any, date string, slot, food int64) map[string]any {
	t.Helper()
	require.Len(t, list, 1, "%v", list)
	is := list[0]
	assert.Equal(t, "H2", is["rule"])
	assert.Equal(t, "no_cooking_day", is["code"])
	assert.Equal(t, "violation", is["severity"])
	assert.Equal(t, date, is["date"])
	assert.EqualValues(t, slot, is["slot_id"])
	assert.Equal(t, map[string]any{"food_id": float64(food)}, is["params"], "the issue names the meal that cooks")
	return is
}

func TestCookDays_HandEditOnANonCookingDayReportsTheMeal(t *testing.T) {
	a := newEditAPI(t)
	a.cookWedSun()
	a.exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, tue, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	is := requireNoCookingDay(t, fresh, tue, a.dinner, a.chili)
	assert.EqualValues(t, body["id"], is["plate_id"], "the issue sits on the meal that cooks: %v", is)
	assert.Empty(t, worse)

	board := a.boardIssues()
	require.Len(t, board, 1, "the edit is saved and the board shows it: %v", board)
	assert.Equal(t, false, board[0].(map[string]any)["accepted"])

	verdict, _ := a.planVerdict()
	assert.EqualValues(t, 1, verdict["breaks"], "the verdict counts the break")

	code, body = a.accept("accept", is)
	require.Equal(t, http.StatusOK, code, body)
	board = a.boardIssues()
	require.Len(t, board, 1)
	assert.Equal(t, true, board[0].(map[string]any)["accepted"], "Keep stores it")
	verdict, _ = a.planVerdict()
	assert.EqualValues(t, 0, verdict["breaks"])
	assert.EqualValues(t, 1, verdict["breaks_kept"])
}

func TestCookDays_LeftoversAndNoHeatAreFine(t *testing.T) {
	a := newEditAPI(t)
	a.cookWedSun()
	sunPlate, _ := a.plateOn(sun, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", sunPlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, tue, a.dinner))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "leftovers of a Sunday batch cook nothing on Tuesday")
	assert.Empty(t, worse)

	muesli := a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class, no_cook) VALUES ('Muesli', 'composed', 'standalone', 1, 'vegan', 1)`)
	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, tue, a.breakfast, muesli))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse = issuesOf(t, body)
	assert.Empty(t, fresh, "a breakfast made without heat is no break")
	assert.Empty(t, worse)
	assert.Empty(t, a.boardIssues())
}

// On Sunday the list offers a new dish for Tuesday cooked ahead with the
// Sunday batch. From Tuesday on that is past: a fresh dish would cook on
// Tuesday, and the list blocks it with the reason the replace reports.
func TestCookDays_AlternativesBlockACookOnANonCookingDay(t *testing.T) {
	a := newEditAPI(t)
	a.cookWedSun()
	sunPlate, _ := a.plateOn(sun, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", sunPlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, tue, a.dinner))
	require.Equal(t, http.StatusCreated, code, body)
	left := int64(body["plates"].([]any)[0].(map[string]any)["id"].(float64))
	require.Empty(t, a.boardIssues())

	clean, _ := a.blockedDishes(left, sun)
	require.NotEmpty(t, clean)
	for _, alt := range clean {
		assert.Equal(t, map[string]any{"date": sun, "slot_id": float64(a.dinner)}, alt.(map[string]any)["cook_at"], "cooked ahead on Sunday")
	}

	_, blocked := a.blockedDishes(left, tue)
	soup := blocked[a.soup]
	require.NotNil(t, soup, "Soup is listed as blocked: %v", blocked)
	breaks := soup["breaks"].([]any)
	require.Len(t, breaks, 1, "%v", breaks)
	assert.Equal(t, "no_cooking_day", breaks[0].(map[string]any)["code"])

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace?today=%s", left, tue),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.soup))
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	requireNoCookingDay(t, fresh, tue, a.dinner, a.soup)
	assert.Equal(t, hardOf(fresh), breaks, "predicted new issues == issues.new of the replace")
}

// Every day cooks by default: the same Tuesday meal breaks nothing.
func TestCookDays_DefaultCooksEveryDay(t *testing.T) {
	a := newEditAPI(t)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, tue, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh)
	assert.Empty(t, worse)
}
