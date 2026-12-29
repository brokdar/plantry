package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// plannerNote is planner_note of GET /api/plan for the week of start.
func (a *genAPI) plannerNote(start string) map[string]any {
	a.t.Helper()
	code, body := a.do(http.MethodGet, "/api/plan?start="+start, "")
	require.Equal(a.t, http.StatusOK, code, body)
	require.Contains(a.t, body, "planner_note")
	n, _ := body["planner_note"].(map[string]any)
	return n
}

// run posts a generate or regenerate, lets it finish and returns its id.
func (a *genAPI) run(path, body string) any {
	a.t.Helper()
	code, res := a.do(http.MethodPost, "/api/plan/"+path+genToday, body)
	require.Equal(a.t, http.StatusAccepted, code, res)
	a.drain()
	return res["run_id"]
}

// The plan shows the note of the run that planned the week. A run for a part
// of it takes the note over only when it filled empty meals with a wish of its
// own, and a run whose meals are gone shows none.
func TestPlanHTTP_PlannerNote(t *testing.T) {
	const week, fill = "2026-11-07", `{"start":"2026-11-07","scope":{"kind":"empty_cells"}`
	a := newGenAPI(t)
	assert.Nil(t, a.plannerNote(week), "a week nobody planned")

	planned := a.run("generate", `{"start":"2026-11-07","instruction":"no meat on Fridays"}`)
	n := a.plannerNote(week)
	require.NotNil(t, n)
	assert.Equal(t, planned, n["run_id"])
	assert.EqualValues(t, 1, n["wish_lines"])
	assert.Contains(t, n["lines"].([]any)[0], "Your wish could not be read", "the wish comes first")
	at, err := time.Parse(time.RFC3339, n["planned_at"].(string))
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), at, time.Minute)
	assert.Nil(t, a.plannerNote("2026-11-14"), "another week")

	a.run("regenerate", `{"start":"2026-11-07","scope":{"kind":"day","date":"2026-11-11"},"instruction":"something quick"}`)
	assert.Equal(t, n, a.plannerNote(week), "a replanned day keeps the note of the week")

	empty := func() {
		t.Helper()
		var id int64
		require.NoError(t, a.db.QueryRow(`SELECT id FROM plates WHERE date = '2026-11-08' AND slot_id = ?`, a.dinner).Scan(&id))
		code, body := a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", id), "")
		require.Equal(t, http.StatusOK, code, body)
	}
	empty()
	a.run("regenerate", fill+"}")
	assert.Equal(t, n, a.plannerNote(week), "filling an empty meal keeps the note of the week")

	empty()
	filled := a.run("regenerate", fill+`,"instruction":"no fish"}`)
	assert.Equal(t, filled, a.plannerNote(week)["run_id"], "a later wish is the one to show")
	_, run := a.do(http.MethodGet, fmt.Sprintf("/api/plan/runs/%.0f", filled), "")
	undo, err := json.Marshal(run["undo"])
	require.NoError(t, err)
	code, body := a.do(http.MethodPost, "/api/plan/revert", string(undo))
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, n, a.plannerNote(week), "undone: the note from before")

	again := a.run("generate", `{"start":"2026-11-07"}`)
	a.exec(fmt.Sprintf(`UPDATE ai_runs SET notes = 'Light days: Mon.' || char(10) || 'Sides added.' WHERE id = %.0f`, again))
	n = a.plannerNote(week)
	assert.Equal(t, again, n["run_id"])
	assert.EqualValues(t, 0, n["wish_lines"])
	assert.Equal(t, []any{"Light days: Mon.", "Sides added."}, n["lines"])
	a.exec(`UPDATE ai_runs SET notes = NULL WHERE kind = 'generate' AND instruction IS NULL`)
	assert.Nil(t, a.plannerNote(week), "a run that noted nothing never shows the note of an earlier one")

	code, body = a.do(http.MethodDelete, "/api/plan?from=2026-11-07&to=2026-11-13", "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Nil(t, a.plannerNote(week), "no meal of a run is left")

	a.run("regenerate", fill+`}`)
	a.exec(`UPDATE ai_runs SET notes = 'Meals left empty: 1.' WHERE id = (SELECT MAX(id) FROM ai_runs)`)
	assert.Equal(t, []any{"Meals left empty: 1."}, a.plannerNote(week)["lines"], "a week only filled up shows that run's")
}
