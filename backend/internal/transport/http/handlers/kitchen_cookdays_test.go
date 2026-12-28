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

// The cooking days: every day by default, saved with the kitchen, kept by a
// save that does not send them, and never empty, unknown or repeated.
func TestKitchenHandler_CookDays(t *testing.T) {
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
	days := func() any {
		code, m := do(http.MethodGet, "")
		require.Equal(t, http.StatusOK, code)
		return m["cook_days"]
	}
	every := []any{0.0, 1.0, 2.0, 3.0, 4.0, 5.0, 6.0}
	assert.Equal(t, every, days(), "a household cooks on every day unless it says otherwise")

	code, m := do(http.MethodPut, `{"minutes_weekday":30,"minutes_weekend":60,"cook_days":[6,2]}`)
	require.Equal(t, http.StatusOK, code, m)
	assert.Equal(t, []any{2.0, 6.0}, m["cook_days"], "Wednesday and Sunday, Monday first")
	assert.Equal(t, []any{2.0, 6.0}, days())

	// A tab from before the setting (no field, or null) keeps the days.
	for _, body := range []string{`{"minutes_weekday":25,"minutes_weekend":60}`, `{"minutes_weekday":25,"minutes_weekend":60,"cook_days":null}`} {
		code, m = do(http.MethodPut, body)
		require.Equal(t, http.StatusOK, code, m)
		assert.Equal(t, []any{2.0, 6.0}, days(), body)
	}

	code, m = do(http.MethodPut, `{"minutes_weekday":30,"minutes_weekend":60,"cook_days":[]}`)
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, "error.profile.no_cook_day", m["message_key"], "one cooking day stays: %v", m)
	for _, bad := range []string{`[7]`, `[-1]`, `[1,1]`} {
		code, m = do(http.MethodPut, `{"minutes_weekday":30,"minutes_weekend":60,"cook_days":`+bad+`}`)
		assert.Equal(t, http.StatusBadRequest, code, bad)
		assert.Equal(t, "error.profile.invalid_kitchen", m["message_key"], bad)
	}
	assert.Equal(t, []any{2.0, 6.0}, days(), "a refused save changes nothing")
}
