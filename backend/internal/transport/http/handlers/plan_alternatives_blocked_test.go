package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What the list of alternatives says a blocked dish would break is what the
// replace then reports (`issues.new` of POST /api/plates/{id}/replace).

const sun = "2030-01-06"

// blockedDishes asks for the alternatives of a plate's main and returns the
// clean ones and the blocked ones by food id.
func (a *editAPI) blockedDishes(plateID int64, today string) (clean []any, blocked map[int64]map[string]any) {
	a.t.Helper()
	code, body := a.do(http.MethodPost, "/api/plan/alternatives?start=2030-01-05&today="+today,
		fmt.Sprintf(`{"plate_id":%d,"what":"main","limit":10}`, plateID))
	require.Equal(a.t, http.StatusOK, code, body)
	blocked = map[int64]map[string]any{}
	list, _ := body["blocked"].([]any)
	for _, e := range list {
		alt := e.(map[string]any)
		blocked[int64(alt["food_id"].(float64))] = alt
	}
	return body["alternatives"].([]any), blocked
}

// hardOf keeps the hard issues of a list as the plan API sends them.
func hardOf(list []map[string]any) []any {
	out := []any{}
	for _, is := range list {
		if is["severity"] == "violation" {
			out = append(out, is)
		}
	}
	return out
}

// Replacing the main of the meal a batch cooks on moves the cook to the
// batch's next meal (R1): the list names the second cooking time that gives
// the next day, and the replace reports exactly that.
func TestPlanAlternatives_PredictsTheReanchorTheReplaceReports(t *testing.T) {
	a := newEditAPI(t)
	id := a.chiliBatch()

	clean, blocked := a.blockedDishes(id, "2030-01-05")
	assert.Empty(t, clean, "every other main moves the Chili cook to Tuesday")
	soup := blocked[a.soup]
	require.NotNil(t, soup, "Soup is listed as blocked: %v", blocked)
	predicted := soup["breaks"].([]any)

	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace", id),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.soup))
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse)
	assert.Equal(t, hardOf(fresh), predicted, "predicted new issues == issues.new of the replace")
}

// requireSoupAsPredicted replaces the main of the Monday plate with Soup and
// requires the replace to report Tuesday's second cooking time, exactly as the
// list of alternatives said.
func (a *editAPI) requireSoupAsPredicted(monPlate int64) {
	a.t.Helper()
	require.Empty(a.t, a.boardIssues())
	clean, blocked := a.blockedDishes(monPlate, "2030-01-05")
	assert.Empty(a.t, clean)
	soup := blocked[a.soup]
	require.NotNil(a.t, soup, "Soup is listed as blocked: %v", blocked)

	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace", monPlate),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.soup))
	require.Equal(a.t, http.StatusOK, code, body)
	fresh, worse := issuesOf(a.t, body)
	requireH2(a.t, fresh, tue, 2)
	assert.Empty(a.t, worse)
	assert.Equal(a.t, hardOf(fresh), soup["breaks"], "predicted new issues == issues.new of the replace")
}

// leftoverOnTue copies the Monday plate to Tuesday dinner as leftovers and
// plans Curry on Tuesday lunch; it returns the Tuesday dinner plate.
func (a *editAPI) leftoverOnTue(monPlate int64) int64 {
	a.t.Helper()
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", monPlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, tue, a.dinner))
	require.Equal(a.t, http.StatusCreated, code, body)
	a.plateOn(tue, a.lunch, a.curry)
	return int64(body["plates"].([]any)[0].(map[string]any)["id"].(float64))
}

// The Monday meal eats from two batches, Chili and Rice, and Tuesday eats the
// leftovers of both. Replacing the Chili keeps the Rice: only the Chili cook
// moves to Tuesday.
func TestPlanAlternatives_PredictsTheReanchorOfOneOfTwoBatches(t *testing.T) {
	a := newEditAPI(t)
	rice := a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Rice', 'composed', 'side_starch', 4, 'vegan')`)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1},{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili, rice))
	require.Equal(t, http.StatusCreated, code, body)
	id := int64(body["id"].(float64))
	a.leftoverOnTue(id)

	sessions := func() map[int64]string {
		_, plan := a.do(http.MethodGet, "/api/plan?start=2030-01-05", "")
		out := map[int64]string{}
		for _, s := range plan["sessions"].([]any) {
			m := s.(map[string]any)
			out[int64(m["food_id"].(float64))] = m["cook_date"].(string)
		}
		return out
	}
	require.Equal(t, map[int64]string{a.chili: mon, rice: mon, a.curry: tue}, sessions(), "Chili and Rice are two batches, both cooked on Monday")

	a.requireSoupAsPredicted(id)
	got := sessions()
	assert.Equal(t, tue, got[a.chili], "the Chili cook moved")
	assert.Equal(t, mon, got[rice], "the Rice cook stayed")
}

// One eats on Monday, three on Tuesday: the cook moves to the Tuesday meal
// all the same.
func TestPlanAlternatives_PredictsTheReanchorWithDifferentEaters(t *testing.T) {
	a := newEditAPI(t)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"eaters":1,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	id := int64(body["id"].(float64))
	left := a.leftoverOnTue(id)
	code, body = a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d", left), `{"eaters":3}`)
	require.Equal(t, http.StatusOK, code, body)
	_, monPlate := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", id), "")
	require.InDelta(t, 1, monPlate["eaters"], 0)
	require.InDelta(t, 3, body["eaters"], 0)

	a.requireSoupAsPredicted(id)
}

// A plain second cooking time: Monday lunch eats Sunday's Curry and Monday
// dinner cooks Chili, so a fresh main at Monday lunch is Monday's second
// cooking time. Today is Monday, so nothing cooks ahead on Sunday.
func TestPlanAlternatives_PredictsTheCookingTimeTheReplaceReports(t *testing.T) {
	a := newEditAPI(t)
	sunPlate, _ := a.plateOn(sun, a.dinner, a.curry)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", sunPlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, mon, a.lunch))
	require.Equal(t, http.StatusCreated, code, body)
	lunch := int64(body["plates"].([]any)[0].(map[string]any)["id"].(float64))
	a.plateOn(mon, a.dinner, a.chili)
	require.Empty(t, a.boardIssues())

	clean, blocked := a.blockedDishes(lunch, mon)
	assert.Empty(t, clean)
	soup := blocked[a.soup]
	require.NotNil(t, soup, "Soup is listed as blocked: %v", blocked)
	predicted := soup["breaks"].([]any)

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace?today=%s", lunch, mon),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.soup))
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Equal(t, hardOf(fresh), predicted, "predicted new issues == issues.new of the replace")
}
