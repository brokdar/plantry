package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/flavor"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodevent"
	"github.com/jaltszeimer/plantry/backend/internal/domain/taste"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// One taste store: a cuisine is in exactly one state (love, rather not or
// try), set from Taste -> Cuisines; try is for cuisines only, at most
// taste.MaxTryCuisines of them, it scores nothing for the planner, and the
// try list is the daily idea's rotation, oldest first.
func TestTasteHandler_CuisineStates(t *testing.T) {
	db := testhelper.NewTestDB(t)
	ctx := context.Background()
	events := foodevent.NewService(sqlite.NewTxRunner(db), sqlite.NewFoodEventRepo(db), map[foodevent.Kind]foodevent.Restorer{}, nil)
	svc := taste.NewService(taste.Deps{
		Store: sqlite.NewTasteRepo(db), Foods: sqlite.NewFoodRepo(db), Events: events,
		History: sqlite.NewFoodEventRepo(db), Attributes: noAttrs{},
	})
	h := handlers.NewTasteHandler(svc)
	r := chi.NewRouter()
	r.Put("/api/taste/items/{id}", h.Put)
	r.Post("/api/taste/cuisines", h.PutCuisine)
	set := func(body string) (int, taste.ItemView) {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/taste/cuisines", strings.NewReader(body)))
		var out struct {
			Item taste.ItemView `json:"item"`
		}
		_ = json.NewDecoder(w.Body).Decode(&out)
		return w.Code, out.Item
	}

	code, eth := set(`{"name":"Ethiopian","polarity":"try"}`)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, taste.ItemView{ID: eth.ID, Level: taste.LevelCuisine, Key: "ethiopian", Scope: taste.ScopeAlways, Source: taste.SourceUser, Polarity: taste.Try}, eth)
	_, thai := set(`{"name":"thai","polarity":"try"}`)
	code, again := set(`{"name":"thai","polarity":"rather_not"}`)
	require.Equal(t, http.StatusOK, code)
	assert.Equal(t, thai.ID, again.ID, "one item per cuisine: the state moves")

	v, err := svc.View(ctx, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, []string{"ethiopian"}, taste.TryCuisines(v.Items), "rather not leaves the rotation")
	items, err := sqlite.NewTasteRepo(db).Items(ctx)
	require.NoError(t, err)
	p := taste.NewProfile(items, time.Now(), time.Time{})
	assert.Zero(t, p.Recipe(flavor.Attributes{Cuisine: "ethiopian"}), "a cuisine to try scores nothing")

	for _, bad := range []string{`{"name":"","polarity":"try"}`, `{"name":"thai","polarity":"never"}`, `{"name":"` + strings.Repeat("x", taste.MaxCuisineRunes+1) + `","polarity":"love"}`} {
		code, _ := set(bad)
		assert.Equal(t, http.StatusBadRequest, code, bad)
	}
	hero, _, err := svc.State(ctx, taste.Ref{Level: taste.LevelHero, Key: "fish"}, taste.Love, taste.ScopeAlways, time.Time{})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/taste/items/"+itoa(hero.ID), strings.NewReader(`{"polarity":"try"}`)))
	assert.Equal(t, http.StatusBadRequest, w.Code, "try is for a cuisine only")

	for i := 1; i < taste.MaxTryCuisines; i++ {
		code, _ := set(`{"name":"c` + itoa(int64(i)) + `","polarity":"try"}`)
		require.Equal(t, http.StatusOK, code, i)
	}
	code, _ = set(`{"name":"one too many","polarity":"try"}`)
	assert.Equal(t, http.StatusBadRequest, code, "at most ten cuisines to try")
	code, _ = set(`{"name":"ethiopian","polarity":"try"}`)
	assert.Equal(t, http.StatusOK, code, "setting try again on a listed one is fine")
}
