package handlers_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// vanishingTrees deletes a food through another connection (outside the
// request's transaction) just before its first tree load, the way a delete in
// another tab or by the agent lands between the list page and the nutrition read.
type vanishingTrees struct {
	*sqlite.FoodRepo
	other *sql.DB
	id    atomic.Int64
}

func (v *vanishingTrees) LookupByIDs(ctx context.Context, ids []int64) (map[int64]*food.Food, error) {
	if id := v.id.Swap(0); id != 0 {
		if _, err := v.other.ExecContext(context.Background(), `DELETE FROM foods WHERE id = ?`, id); err != nil {
			return nil, err
		}
	}
	return v.FoodRepo.LookupByIDs(ctx, ids)
}

// A concurrent delete must not turn the whole recipe list into a 404 (the
// client keeps stale data on a 4xx): the page and the nutrition trees are read
// in one transaction, so both see the same snapshot.
func TestFoodHandler_List_ReadsPageAndTreesFromOneSnapshot(t *testing.T) {
	db := testhelper.NewTestDB(t)
	var path string
	require.NoError(t, db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path))
	other, err := sql.Open("sqlite", testhelper.DSN(path))
	require.NoError(t, err)
	other.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = other.Close() })

	repo := sqlite.NewFoodRepo(db)
	trees := &vanishingTrees{FoodRepo: repo, other: other}
	h := handlers.NewFoodHandler(food.NewService(repo), food.NewNutritionResolver(trees), nil).
		WithTx(sqlite.NewTxRunner(db))
	r := chi.NewRouter()
	r.Post("/api/foods", h.Create)
	r.Get("/api/foods", h.List)

	post := func(body string) int64 {
		resp := httptest.NewRecorder()
		r.ServeHTTP(resp, httptest.NewRequest(http.MethodPost, "/api/foods", bytes.NewBufferString(body)))
		require.Equal(t, http.StatusCreated, resp.Code, resp.Body.String())
		var got map[string]any
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		return int64(got["id"].(float64))
	}
	leaf := post(`{"name":"Reis","kind":"leaf"}`)
	dish := post(fmt.Sprintf(`{"name":"Reispfanne","kind":"composed","role":"main","reference_portions":2,`+
		`"children":[{"child_id":%d,"amount":100,"unit":"g"}]}`, leaf))
	trees.id.Store(dish)

	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/foods?kind=composed", nil))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	var got struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Len(t, got.Items, 1)
}
