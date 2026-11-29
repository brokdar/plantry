package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/agent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// Phase 4 B5: the conversation lists its changes; POST
// /api/ai/changes/{id}/undo undoes one (D13). The undo paths themselves are
// covered in domain/agent/changes_test.go.

func TestAIChanges_ConversationAndUndo(t *testing.T) {
	db := testhelper.NewTestDB(t)
	h, _ := newAIHandlerWithPlan(t, db, agent.PlanContext{
		Build: testsvc.PlanningDeps(db).Builder.Build, Summary: planning.RenderPlanSummary,
	})
	mustExecDB := func(q string, args ...any) {
		t.Helper()
		_, err := db.Exec(q, args...)
		require.NoError(t, err, q)
	}
	mustExecDB(`INSERT INTO ai_conversations (id, title) VALUES (5, 'Chili')`)
	mustExecDB(`INSERT INTO ai_runs (id, kind, started_at, conversation_id) VALUES (9, 'chat', '2026-11-01 10:00:00', 5)`)
	mustExecDB(`INSERT INTO ai_changes (id, run_id, step_seq, tool, text_key, params_json, run_ids_json, dates_json, plate_ids_json, session_ids_json)
		VALUES (1, 9, 2, 'set_plate_eaters', 'set_plate_eaters', '{"name":"Chili","eaters":3}', '[9]', '["2026-11-07"]', '[4]', '[]')`)
	mustExecDB(`INSERT INTO ai_changes (id, run_id, step_seq, tool, text_key, params_json, run_ids_json, dates_json, plate_ids_json, session_ids_json, undone_at)
		VALUES (2, 9, 3, 'confirm', 'confirm', '{"count":1}', '[9]', '[]', '[]', '[]', '2026-11-01 10:05:00')`)

	r := chi.NewRouter()
	r.Get("/api/ai/conversations/{id}", h.GetConversation)
	r.Post("/api/ai/changes/{id}/undo", h.UndoChange)
	do := func(method, url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, url, nil))
		return w
	}

	// B5-AC5
	w := do(http.MethodGet, "/api/ai/conversations/5")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var conv struct {
		Changes []map[string]any `json:"changes"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &conv))
	require.Len(t, conv.Changes, 2)
	first := conv.Changes[0]
	assert.Equal(t, 1.0, first["id"])
	assert.Equal(t, 9.0, first["run_id"])
	assert.Equal(t, "set_plate_eaters", first["text_key"])
	assert.Equal(t, map[string]any{"name": "Chili", "eaters": 3.0}, first["params"])
	assert.Equal(t, []any{"2026-11-07"}, first["dates"])
	assert.Equal(t, []any{4.0}, first["plate_ids"])
	assert.Equal(t, []any{}, first["session_ids"])
	assert.Equal(t, false, first["undoable"], "no event, no cell: nothing to undo")
	assert.Nil(t, first["undone_at"])
	assert.Contains(t, first, "undone_at")
	assert.Equal(t, "2026-11-01T10:05:00Z", conv.Changes[1]["undone_at"])

	// Undo: a change with nothing to revert is refused; the shape of a cell
	// change (still as it left the cell), then the second undo, an unknown
	// and a bad id.
	w = do(http.MethodPost, "/api/ai/changes/1/undo")
	assert.Equal(t, http.StatusConflict, w.Code, "nothing to undo")
	assert.Equal(t, "error.ai.change_not_undoable", messageKey(t, w))
	mustExecDB(`INSERT INTO ai_changes (id, run_id, step_seq, tool, text_key, params_json, run_ids_json, dates_json, plate_ids_json, session_ids_json, availability_before_json)
		VALUES (3, 9, 4, 'set_availability', 'set_availability_plan', '{}', '[9]', '[]', '[]', '[]', '{"date":"2026-11-07","slot_id":1,"override":null,"after":null}')`)
	w = do(http.MethodPost, "/api/ai/changes/3/undo")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"plate_ids":[],"session_ids":[],"cells":["2026-11-07|1"]}`, w.Body.String())
	w = do(http.MethodPost, "/api/ai/changes/3/undo")
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "error.ai.change_undone", messageKey(t, w))
	w = do(http.MethodPost, "/api/ai/changes/77/undo")
	assert.Equal(t, http.StatusNotFound, w.Code)
	w = do(http.MethodPost, "/api/ai/changes/abc/undo")
	assert.Equal(t, http.StatusBadRequest, w.Code)

	w = do(http.MethodGet, "/api/ai/conversations/5")
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &conv))
	assert.Nil(t, conv.Changes[0]["undone_at"], "the refused undo marks nothing")
	assert.NotNil(t, conv.Changes[2]["undone_at"])
}

// PR C1: POST /api/ai/changes/{id}/undo takes an optional {"cells": [...]}
// body; the conversation carries each change's cells with their group state.
func TestAIChanges_UndoCellsBody(t *testing.T) {
	db := testhelper.NewTestDB(t)
	h, _ := newAIHandlerWithPlan(t, db, agent.PlanContext{
		Build: testsvc.PlanningDeps(db).Builder.Build, Summary: planning.RenderPlanSummary,
	})
	mustExecDB := func(q string, args ...any) {
		t.Helper()
		_, err := db.Exec(q, args...)
		require.NoError(t, err, q)
	}
	mustExecDB(`INSERT INTO ai_conversations (id, title) VALUES (5, 'Cells')`)
	mustExecDB(`INSERT INTO ai_runs (id, kind, started_at, conversation_id) VALUES (9, 'chat', '2026-11-01 10:00:00', 5)`)
	cells := `[{"date":"2026-11-07","slot_id":1,"override":null,"after":null},{"date":"2026-11-08","slot_id":1,"override":null,"after":null}]`
	insert := func(id int) {
		mustExecDB(`INSERT INTO ai_changes (id, run_id, step_seq, tool, text_key, params_json, run_ids_json, dates_json, plate_ids_json, session_ids_json, availability_before_json)
			VALUES (?, 9, ?, 'set_availability', 'apply_changes', '{}', '[9]', '[]', '[]', '[]', ?)`, id, id, cells)
	}
	insert(1)
	insert(2)

	r := chi.NewRouter()
	r.Get("/api/ai/conversations/{id}", h.GetConversation)
	r.Post("/api/ai/changes/{id}/undo", h.UndoChange)
	do := func(url, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		var rd *strings.Reader
		req := httptest.NewRequest(http.MethodPost, url, nil)
		if body != "" {
			rd = strings.NewReader(body)
			req = httptest.NewRequest(http.MethodPost, url, rd)
		}
		r.ServeHTTP(w, req)
		return w
	}
	states := func() map[string]string {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/ai/conversations/5", nil))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var conv struct {
			Changes []struct {
				ID    int `json:"id"`
				Cells []struct {
					Key   string `json:"key"`
					State string `json:"state"`
					Group int    `json:"group"`
				} `json:"cells"`
			} `json:"changes"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &conv))
		out := map[string]string{}
		for _, c := range conv.Changes {
			for _, cell := range c.Cells {
				out[fmt.Sprintf("%d:%s", c.ID, cell.Key)] = cell.State
			}
		}
		return out
	}
	assert.Equal(t, map[string]string{
		"1:2026-11-07|1": "applied", "1:2026-11-08|1": "applied",
		"2:2026-11-07|1": "applied", "2:2026-11-08|1": "applied",
	}, states())

	w := do("/api/ai/changes/1/undo", `{"cells":["2026-11-07|1"]}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"plate_ids":[],"session_ids":[],"cells":["2026-11-07|1"]}`, w.Body.String())
	assert.Equal(t, "undone", states()["1:2026-11-07|1"])
	assert.Equal(t, "applied", states()["1:2026-11-08|1"])

	w = do("/api/ai/changes/1/undo", `{"cells":["2026-11-07|1"]}`)
	assert.Equal(t, http.StatusConflict, w.Code)
	assert.Equal(t, "error.ai.change_undone", messageKey(t, w))
	w = do("/api/ai/changes/1/undo", `{"cells":["2030-01-01|1"]}`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "error.ai.cell_not_in_change", messageKey(t, w))
	w = do("/api/ai/changes/1/undo", `{"cells":`)
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// No body: the whole change, minus what is undone.
	w = do("/api/ai/changes/1/undo", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.JSONEq(t, `{"plate_ids":[],"session_ids":[],"cells":["2026-11-08|1"]}`, w.Body.String())
	assert.Equal(t, "undone", states()["1:2026-11-08|1"])
	assert.Equal(t, "applied", states()["2:2026-11-08|1"])
}

// An undo body with an empty cells list is a 400, not a whole-change undo.
func TestAIChanges_UndoEmptyCellsIs400(t *testing.T) {
	db := testhelper.NewTestDB(t)
	h, _ := newAIHandlerWithPlan(t, db, agent.PlanContext{})
	r := chi.NewRouter()
	r.Post("/api/ai/changes/{id}/undo", h.UndoChange)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/ai/changes/1/undo", strings.NewReader(`{"cells":[]}`))
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Equal(t, "error.ai.cells_empty", messageKey(t, w))
}

// PR D: the conversation carries the facts of its tool calls as steps, by run
// then seq, in the shape the client reads; a conversation without any lists [].
func TestAIConversation_Steps(t *testing.T) {
	db := testhelper.NewTestDB(t)
	h, _ := newAIHandlerWithPlan(t, db, agent.PlanContext{
		Build: testsvc.PlanningDeps(db).Builder.Build, Summary: planning.RenderPlanSummary,
	})
	mustExecDB := func(q string, args ...any) {
		t.Helper()
		_, err := db.Exec(q, args...)
		require.NoError(t, err, q)
	}
	mustExecDB(`INSERT INTO ai_conversations (id, title) VALUES (5, 'Steps'), (6, 'Empty')`)
	mustExecDB(`INSERT INTO ai_runs (id, kind, started_at, conversation_id) VALUES (9, 'chat', '2026-11-01 10:00:00', 5), (10, 'chat', '2026-11-01 11:00:00', 5), (11, 'chat', '2026-11-01 12:00:00', 6)`)
	mustExecDB(`INSERT INTO ai_step_facts (run_id, seq, tool_use_id, tool, kind, text_key, params_json, status, message_key, issues_json, change_id, duration_ms)
		VALUES (10, 3, 'tu_b', 'apply_changes', 'write', 'apply_changes', '{"count":2}', 'error', 'error.ai.refused', NULL, NULL, 40),
		       (9, 4, 'tu_a2', 'apply_changes', 'write', 'apply_changes', '{"count":1}', 'ok', NULL, '{"new":[{"rule":"S2","code":"day_energy"}],"resolved":[]}', 7, 120),
		       (9, 2, 'tu_a1', 'get_plan', 'read', 'read_plan', '{"from":"2026-11-02","to":"2026-11-08"}', 'ok', NULL, NULL, NULL, 15)`)

	r := chi.NewRouter()
	r.Get("/api/ai/conversations/{id}", h.GetConversation)
	get := func(id int) []map[string]any {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/ai/conversations/%d", id), nil))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var conv struct {
			Steps []map[string]any `json:"steps"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &conv))
		require.NotNil(t, conv.Steps, "steps is [] not null")
		return conv.Steps
	}

	steps := get(5)
	require.Len(t, steps, 3)
	var order []any
	for _, s := range steps {
		order = append(order, s["tool_use_id"])
	}
	assert.Equal(t, []any{"tu_a1", "tu_a2", "tu_b"}, order, "by run, then seq")
	assert.Equal(t, map[string]any{
		"run_id": 9.0, "seq": 2.0, "tool_use_id": "tu_a1", "tool": "get_plan", "kind": "read", "text_key": "read_plan",
		"params": map[string]any{"from": "2026-11-02", "to": "2026-11-08"}, "status": "ok", "duration_ms": 15.0,
	}, steps[0])
	assert.Equal(t, 7.0, steps[1]["change_id"])
	assert.Equal(t, map[string]any{
		"new":      []any{map[string]any{"rule": "S2", "code": "day_energy"}},
		"resolved": []any{},
	}, steps[1]["issues"])
	assert.Equal(t, "error.ai.refused", steps[2]["message_key"])
	assert.Empty(t, get(6), "another conversation's steps are not listed")
}
