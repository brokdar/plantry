package handlers_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
	transport "github.com/jaltszeimer/plantry/backend/internal/transport/http"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// A hand edit reports the rules it breaks (`issues` of the write response).
// The household cooks once a day (plan.max_cook_occasions_per_day = 1, the
// default), so a second cooking time on a day is H2. Mon is 2030-01-07.

const (
	mon = "2030-01-07"
	tue = "2030-01-08"
)

type editAPI struct {
	*planAPI
	breakfast, soup int64
}

func newEditAPI(t *testing.T) *editAPI {
	t.Helper()
	db := testhelper.NewTestDB(t)
	plates, avail := testsvc.Plan(db)
	check := handlers.NewEditCheck(testsvc.PlanView(db), time.Now)
	a := &editAPI{planAPI: &planAPI{t: t, db: db}}
	a.router = transport.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), http.NotFoundHandler(), transport.Handlers{
		Plates:       handlers.NewPlateHandler(plates).WithEditCheck(check),
		CookSessions: handlers.NewCookSessionHandler(plates).WithEditCheck(check),
		PlanWrite:    handlers.NewPlanWriteHandler(plates).WithEditCheck(check),
		Availability: handlers.NewAvailabilityHandler(avail).WithEditCheck(check),
		PlanRead:     handlers.NewPlanReadHandler(testsvc.PlanView(db)),
	})
	a.breakfast = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.breakfast', 'egg', 0, 1)`)
	a.lunch = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.lunch', 'sun', 1, 1)`)
	a.dinner = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 2, 1)`)
	a.insert(`INSERT INTO app_settings (key, value) VALUES ('plan.shopping_day', '5')`) // weeks start on Sat 2030-01-05
	// A diet class each, so no food opens an "unknown diet" warning.
	a.chili = a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Chili', 'composed', 'main', 4, 'vegan')`)
	a.curry = a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Curry', 'composed', 'main', 2, 'vegan')`)
	a.soup = a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Soup', 'composed', 'main', 2, 'vegan')`)
	_, err := db.Exec(`UPDATE user_profile SET household_portions = 2 WHERE id = 1`)
	require.NoError(t, err)
	return a
}

// issuesOf reads a write response's `issues` and requires the check to have
// run.
func issuesOf(t *testing.T, body map[string]any) (fresh, worse []map[string]any) {
	t.Helper()
	is, ok := body["issues"].(map[string]any)
	require.True(t, ok, "the response carries issues: %v", body)
	require.Equal(t, true, is["checked"])
	list := func(key string) []map[string]any {
		raw, ok := is[key].([]any)
		require.True(t, ok, "issues.%s is a list, never null", key)
		out := make([]map[string]any, len(raw))
		for i, it := range raw {
			out[i] = it.(map[string]any)
		}
		return out
	}
	return list("new"), list("worsened")
}

// requireH2 requires list to be exactly the day's "too many cooking times"
// in the shape GET /api/plan sends.
func requireH2(t *testing.T, list []map[string]any, date string, count int) {
	t.Helper()
	require.Len(t, list, 1, "%v", list)
	assert.Equal(t, map[string]any{
		"rule": "H2", "code": "too_many_cook_occasions", "severity": "violation", "date": date,
		"params": map[string]any{"count": float64(count), "max": float64(1)},
	}, list[0])
}

// boardIssues are the issues GET /api/plan shows for the test's week.
func (a *editAPI) boardIssues() []any {
	a.t.Helper()
	code, body := a.do(http.MethodGet, "/api/plan?start=2030-01-05", "")
	require.Equal(a.t, http.StatusOK, code, body)
	return body["issues"].([]any)
}

// chiliBatch plans Chili on Mon dinner with its leftovers on Tue dinner and
// Curry on Tue lunch: one cooking time a day. Taking Chili off Mon moves its
// cook to Tue dinner (R1), the second cooking time of Tue.
func (a *editAPI) chiliBatch() (monPlate int64) {
	a.t.Helper()
	monPlate, _ = a.plateOn(mon, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", monPlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, tue, a.dinner))
	require.Equal(a.t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(a.t, body)
	require.Empty(a.t, fresh, "leftovers add no cooking time")
	require.Empty(a.t, worse)
	a.plateOn(tue, a.lunch, a.curry)
	require.Empty(a.t, a.boardIssues())
	return monPlate
}

func TestEditIssues_AddOpensH2(t *testing.T) {
	a := newEditAPI(t)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "the day's first cooking time breaks nothing")
	assert.Empty(t, worse)

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.lunch, a.curry))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse = issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Empty(t, worse)
	assert.Len(t, a.boardIssues(), 1, "the edit is saved and the board shows the same issue")
}

func TestEditIssues_AddComponentCookedElsewhereOpensH2(t *testing.T) {
	a := newEditAPI(t)
	id, _ := a.plateOn(mon, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/components", id),
		fmt.Sprintf(`{"food_id":%d,"portions":1,"cook_at":{"date":%q,"slot_id":%d}}`, a.curry, mon, a.lunch))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
}

func TestEditIssues_NeutralEditReportsNothing(t *testing.T) {
	a := newEditAPI(t)
	id, _ := a.plateOn(mon, a.dinner, a.chili)
	comp := a.plateComponent(id)

	for name, call := range map[string]func() (int, map[string]any){
		"note": func() (int, map[string]any) {
			return a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d", id), `{"note":"with rice"}`)
		},
		"quantity": func() (int, map[string]any) {
			return a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d/components/%d", id, comp), `{"portions":1.5}`)
		},
		"pin": func() (int, map[string]any) {
			return a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/confirm", id), "")
		},
	} {
		code, body := call()
		require.Equal(t, http.StatusOK, code, "%s: %v", name, body)
		fresh, worse := issuesOf(t, body)
		assert.Empty(t, fresh, name)
		assert.Empty(t, worse, name)
	}
}

func (a *editAPI) plateComponent(plateID int64) int64 {
	a.t.Helper()
	code, body := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", plateID), "")
	require.Equal(a.t, http.StatusOK, code, body)
	return int64(body["components"].([]any)[0].(map[string]any)["id"].(float64))
}

func TestEditIssues_ReplaceThatMovesACookOpensH2(t *testing.T) {
	a := newEditAPI(t)
	id := a.chiliBatch()
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace", id),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.soup))
	require.Equal(t, http.StatusOK, code, body)
	require.NotEmpty(t, body["also_changed"], "the Chili cook moved to Tuesday")
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse)
}

func TestEditIssues_DeleteThatMovesACookOpensH2(t *testing.T) {
	a := newEditAPI(t)
	id := a.chiliBatch()
	code, body := a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", id), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse, "an emptied cell is the edit, not a rule it broke")
}

func TestEditIssues_MoveOpensH2AndDryRunSavesNothing(t *testing.T) {
	a := newEditAPI(t)
	a.plateOn(mon, a.dinner, a.chili)
	id, _ := a.plateOn(tue, a.lunch, a.curry)
	move := fmt.Sprintf(`{"date":%q,"slot_id":%d}`, mon, a.lunch)

	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move?dry_run=1", id), move)
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	_, plate := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", id), "")
	assert.Equal(t, tue, plate["date"], "a dry run moves nothing")
	assert.Empty(t, a.boardIssues(), "and opens nothing")

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move", id), move)
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Empty(t, worse)
	assert.Len(t, a.boardIssues(), 1)
}

func TestEditIssues_AwayThatMovesACookOpensH2(t *testing.T) {
	a := newEditAPI(t)
	a.chiliBatch()
	away := fmt.Sprintf(`{"date":%q}`, mon)

	code, body := a.do(http.MethodPost, "/api/availability/away?today=2030-01-06&dry_run=1", away)
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, a.boardIssues(), "a dry run opens nothing")

	code, body = a.do(http.MethodPost, "/api/availability/away?today=2030-01-06", away)
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse)

	// Back home: the cell override goes, the cook stays where it moved.
	code, body = a.do(http.MethodDelete, fmt.Sprintf("/api/availability/%s/%d", mon, a.dinner), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse = issuesOf(t, body)
	assert.Empty(t, fresh)
	assert.Empty(t, worse)
}

func TestEditIssues_AThirdCookingTimeIsWorsened(t *testing.T) {
	a := newEditAPI(t)
	a.plateOn(mon, a.dinner, a.chili)
	a.plateOn(mon, a.lunch, a.curry)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "the day was over its cooking times before")
	requireH2(t, worse, mon, 3)
}

// A handler without the check (tests) answers as before: no `issues`.
func TestEditIssues_WithoutCheckHasNoIssues(t *testing.T) {
	a := newMealAPI(t)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	assert.NotContains(t, body, "issues")
}
