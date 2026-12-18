package handlers_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Phase 3 §3.1: state endpoints and the state fields of plates and sessions.

func ids(v any) []int64 {
	out := []int64{}
	for _, x := range v.([]any) {
		out = append(out, int64(x.(float64)))
	}
	return out
}

func TestPlanStateHTTP_ConfirmUnlockAndFields(t *testing.T) {
	a := newPlanAPI(t)
	pid, sid := a.sunChili()

	_, p := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", pid), "")
	assert.Equal(t, "confirmed", p["state"], "the user's plate is confirmed")
	assert.Contains(t, p, "ai_run_id")
	assert.Nil(t, p["ai_run_id"])
	// D19: no model prose reaches the client, only reason_code.
	assert.NotContains(t, p, "reason")
	_, s := a.do(http.MethodGet, fmt.Sprintf("/api/cook-sessions/%d", sid), "")
	assert.Equal(t, "confirmed", s["state"])
	assert.Contains(t, s, "ai_run_id")
	assert.NotContains(t, s, "reason")

	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/unlock", pid), "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []int64{pid}, ids(body["plate_ids"]))
	assert.Equal(t, []int64{sid}, ids(body["session_ids"]))
	_, p = a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", pid), "")
	assert.Equal(t, "draft", p["state"])

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/cook-sessions/%d/confirm", sid), "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []int64{pid}, ids(body["plate_ids"]))
	_, s = a.do(http.MethodGet, fmt.Sprintf("/api/cook-sessions/%d", sid), "")
	assert.Equal(t, "confirmed", s["state"])

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/cook-sessions/%d/unlock", sid), "")
	require.Equal(t, http.StatusOK, code, body)
	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/confirm", pid), "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []int64{sid}, ids(body["session_ids"]))

	// The plan read model carries the state too.
	code, plan := a.do(http.MethodGet, "/api/plan?start=2026-10-26&today=2026-10-31", "")
	require.Equal(t, http.StatusOK, code, plan)
	assert.Equal(t, "confirmed", plan["sessions"].([]any)[0].(map[string]any)["state"])
}

// The plan simply stands (plan redesign D1): accept, unaccept and discard
// are gone.
func TestPlanStateHTTP_NoAcceptOrDiscard(t *testing.T) {
	a := newPlanAPI(t)
	a.sunChili()
	for _, path := range []string{"/api/plan/accept", "/api/plan/unaccept", "/api/plan/discard"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"from":"2026-11-01","to":"2026-11-07"}`))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.router.ServeHTTP(w, req)
		assert.Contains(t, []int{http.StatusNotFound, http.StatusMethodNotAllowed}, w.Code, path)
	}
}

func TestPlanStateHTTP_BadRequests(t *testing.T) {
	a := newPlanAPI(t)
	tests := []struct {
		name, method, path, body string
		status                   int
		key                      string
	}{
		{"confirm unknown plate", http.MethodPost, "/api/plates/999/confirm", "", http.StatusNotFound, "error.not_found"},
		{"unlock unknown session", http.MethodPost, "/api/cook-sessions/999/unlock", "", http.StatusNotFound, "error.not_found"},
		{"confirm non-numeric", http.MethodPost, "/api/plates/abc/confirm", "", http.StatusBadRequest, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := a.do(tt.method, tt.path, tt.body)
			assert.Equal(t, tt.status, code, body)
			if tt.key != "" {
				assert.Equal(t, tt.key, body["message_key"])
			}
		})
	}
}
