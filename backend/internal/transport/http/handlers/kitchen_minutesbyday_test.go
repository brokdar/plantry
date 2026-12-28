package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/kitchen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// The minutes per day: none by default, saved with the kitchen, kept by a
// save that does not send them, cleared by an empty list, and refused unless
// they are seven values in range.
func TestKitchenHandler_MinutesByDay(t *testing.T) {
	db := testhelper.NewTestDB(t)
	h := handlers.NewKitchenHandler(profile.NewService(sqlite.NewProfileRepo(db)), kitchen.NewService(sqlite.NewKitchenRepo(db)))
	r := chi.NewRouter()
	r.Get("/api/kitchen", h.Get)
	r.Put("/api/kitchen", h.Update)
	do := func(method, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, "/api/kitchen", strings.NewReader(body)))
		var m map[string]any
		require.NoError(t, json.NewDecoder(w.Body).Decode(&m))
		return w.Code, m
	}
	stored := func() any {
		code, m := do(http.MethodGet, "")
		require.Equal(t, http.StatusOK, code)
		return m["minutes_by_day"]
	}
	assert.Equal(t, []any{}, stored(), "a household gives none unless it says otherwise")

	const base = `{"minutes_weekday":30,"minutes_weekend":60`
	week := []any{15.0, 15.0, 90.0, 15.0, 15.0, 60.0, 90.0}
	code, m := do(http.MethodPut, base+`,"minutes_by_day":[15,15,90,15,15,60,90]}`)
	require.Equal(t, http.StatusOK, code, m)
	assert.Equal(t, week, m["minutes_by_day"])
	assert.Equal(t, week, stored())

	// A tab from before the setting (no field, or null) keeps them.
	for _, body := range []string{base + `}`, base + `,"minutes_by_day":null}`} {
		code, m = do(http.MethodPut, body)
		require.Equal(t, http.StatusOK, code, m)
		assert.Equal(t, week, stored(), body)
	}

	for _, bad := range []string{`[30]`, `[30,30,30,30,30,30]`, `[30,30,30,30,30,30,30,30]`, `[30,4,30,30,30,30,30]`, `[30,30,30,30,30,30,481]`} {
		code, m = do(http.MethodPut, base+`,"minutes_by_day":`+bad+`}`)
		assert.Equal(t, http.StatusBadRequest, code, bad)
		assert.Equal(t, "error.profile.invalid_kitchen", m["message_key"], bad)
	}
	assert.Equal(t, week, stored(), "a refused save changes nothing")

	code, m = do(http.MethodPut, base+`,"minutes_by_day":[]}`)
	require.Equal(t, http.StatusOK, code, m)
	assert.Equal(t, []any{}, stored(), "an empty list clears them")
}
