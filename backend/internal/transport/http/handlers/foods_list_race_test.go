package handlers_test

import (
	"bytes"
	"context"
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
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// racyTrees fails its first armed tree load the way a food deleted between the
// list page and the nutrition read does.
type racyTrees struct {
	*sqlite.FoodRepo
	armed atomic.Bool
}

func (r *racyTrees) LookupByIDs(ctx context.Context, ids []int64) (map[int64]*food.Food, error) {
	if r.armed.CompareAndSwap(true, false) {
		return nil, fmt.Errorf("%w: food gone during nutrition resolve", domain.ErrNotFound)
	}
	return r.FoodRepo.LookupByIDs(ctx, ids)
}

// A concurrent delete must not turn the whole recipe list into a 404 (the
// client keeps stale data on a 4xx): the list is read again.
func TestFoodHandler_List_RetriesWhenAFoodVanishesMidRead(t *testing.T) {
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewFoodRepo(db)
	trees := &racyTrees{FoodRepo: repo}
	h := handlers.NewFoodHandler(food.NewService(repo), food.NewNutritionResolver(trees), nil)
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
	post(fmt.Sprintf(`{"name":"Reispfanne","kind":"composed","role":"main","reference_portions":2,`+
		`"children":[{"child_id":%d,"amount":100,"unit":"g"}]}`, leaf))
	trees.armed.Store(true)

	resp := httptest.NewRecorder()
	r.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/api/foods?kind=composed", nil))
	require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
	var got struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
	assert.Len(t, got.Items, 1)
}
