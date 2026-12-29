package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func putAllergens(t *testing.T, r http.Handler, id any, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/foods/%v/allergens", id), bytes.NewBufferString(body)))
	return w
}

func leafGroup(code string, holds bool, source string) map[string]any {
	return map[string]any{"code": code, "holds": holds, "source": source}
}

// An ingredient lists its allergen groups and where the knowledge comes from,
// the denied ones too; null takes a word back.
func TestFoodHandler_Allergens_SetAndClear(t *testing.T) {
	r := setupFoodRouter(t)
	ketchup, broth := createLeaf(t, r, "Ketchup"), createLeaf(t, r, "Gemüsebrühe")
	assert.Equal(t, []any{}, getFood(t, r, ketchup)["allergens"], "a list, never null")
	assert.Equal(t, []any{leafGroup("gluten", true, "detected"), leafGroup("celery", true, "detected")}, getFood(t, r, broth)["allergens"])

	w := putAllergens(t, r, ketchup, `{"allergens":{"celery":true}}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var put map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &put))
	assert.Equal(t, []any{leafGroup("celery", true, "user")}, put["allergens"])
	assert.Contains(t, put, "used_in_count", "a full leaf food")

	w = putAllergens(t, r, broth, `{"allergens":{"celery":false,"dairy":true}}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []any{
		leafGroup("dairy", true, "user"), leafGroup("lactose", true, "user"),
		leafGroup("gluten", true, "detected"), leafGroup("celery", false, "user"),
	}, getFood(t, r, broth)["allergens"])

	w = putAllergens(t, r, broth, `{"allergens":{"celery":null}}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []any{
		leafGroup("dairy", true, "user"), leafGroup("lactose", true, "user"),
		leafGroup("gluten", true, "detected"), leafGroup("celery", true, "detected"),
	}, getFood(t, r, broth)["allergens"], "detection is back, the other word stays")

	// Saving the ingredient in its editor keeps the words.
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/foods/%d", ketchup), bytes.NewBufferString(`{"name":"Tomatenketchup","kind":"leaf","kcal_100g":110}`)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []any{leafGroup("celery", true, "user")}, getFood(t, r, ketchup)["allergens"])
}

// The stored words and what the names show are listed apart from what follows
// from them: the editor must not take "lactose, because of dairy" for the
// user's own word on lactose.
func TestFoodHandler_Allergens_WordsAndNamesApart(t *testing.T) {
	r := setupFoodRouter(t)
	broth := createLeaf(t, r, "Gemüsebrühe")
	before := getFood(t, r, broth)
	assert.Equal(t, map[string]any{}, before["allergen_words"], "an object, never null")
	assert.Equal(t, []any{"gluten", "celery"}, before["allergens_in_name"])

	require.Equal(t, http.StatusOK, putAllergens(t, r, broth, `{"allergens":{"dairy":true,"celery":false}}`).Code)
	got := getFood(t, r, broth)
	assert.Equal(t, map[string]any{"dairy": true, "celery": false}, got["allergen_words"])
	assert.Equal(t, []any{"gluten", "celery"}, got["allergens_in_name"], "the names show it still")
	assert.Contains(t, got["allergens"], leafGroup("lactose", true, "user"))

	rice := createLeaf(t, r, "Reis")
	assert.Equal(t, []any{}, getFood(t, r, rice)["allergens_in_name"], "a list, never null")
	assert.NotContains(t, getFood(t, r, createRecipe(t, r, "Reispfanne", rice)), "allergen_words", "ingredients only")
}

// A recipe holds what its ingredients hold, those of a recipe inside it too,
// each group with every ingredient that brings it; a denied group is not listed.
func TestFoodHandler_Allergens_RecipeNamesTheIngredient(t *testing.T) {
	r := setupFoodRouter(t)
	ketchup, broth, rice := createLeaf(t, r, "Ketchup"), createLeaf(t, r, "Gemüsebrühe"), createLeaf(t, r, "Reis")
	sauce := createRecipe(t, r, "Sauce", ketchup)
	dish := createRecipe(t, r, "Reispfanne", rice, sauce, broth)
	require.Equal(t, http.StatusOK, putAllergens(t, r, ketchup, `{"allergens":{"mustard":true}}`).Code)
	require.Equal(t, http.StatusOK, putAllergens(t, r, broth, `{"allergens":{"celery":false}}`).Code)

	of := func(code, source string, id int64, name string) map[string]any {
		return map[string]any{"code": code, "holds": true, "source": source, "food_id": float64(id), "ingredient": name}
	}
	assert.Equal(t, []any{of("gluten", "detected", broth, "Gemüsebrühe"), of("mustard", "user", ketchup, "Ketchup")}, getFood(t, r, dish)["allergens"])
	assert.Equal(t, []any{}, getFood(t, r, createRecipe(t, r, "Reis pur", rice))["allergens"])

	// Who leaves out the ketchup must see that the broth holds celery too.
	require.Equal(t, http.StatusOK, putAllergens(t, r, ketchup, `{"allergens":{"celery":true}}`).Code)
	require.Equal(t, http.StatusOK, putAllergens(t, r, broth, `{"allergens":{"celery":null}}`).Code)
	assert.Equal(t, []any{
		of("gluten", "detected", broth, "Gemüsebrühe"),
		of("celery", "user", ketchup, "Ketchup"), of("celery", "detected", broth, "Gemüsebrühe"),
		of("mustard", "user", ketchup, "Ketchup"),
	}, getFood(t, r, dish)["allergens"])
}

func TestFoodHandler_Allergens_SetErrors(t *testing.T) {
	r := setupFoodRouter(t)
	leaf := createLeaf(t, r, "Ketchup")
	recipe := createRecipe(t, r, "Sauce", leaf)
	for _, tt := range []struct {
		name   string
		id     any
		body   string
		status int
		key    string
	}{
		{"unknown group", leaf, `{"allergens":{"celery":true,"sulphites":true}}`, http.StatusBadRequest, "error.food.invalid_allergen"},
		{"a recipe", recipe, `{"allergens":{"celery":true}}`, http.StatusBadRequest, "error.food.allergen_leaf_only"},
		{"nothing given", leaf, `{"allergens":{}}`, http.StatusBadRequest, "error.invalid_body"},
		{"no allergens key", leaf, `{"celery":true}`, http.StatusBadRequest, "error.invalid_body"},
		{"malformed body", leaf, `{`, http.StatusBadRequest, "error.invalid_body"},
		{"word not a boolean", leaf, `{"allergens":{"celery":"traces"}}`, http.StatusBadRequest, "error.invalid_body"},
		{"non-numeric id", "abc", `{"allergens":{"celery":true}}`, http.StatusBadRequest, "error.invalid_id"},
		{"unknown food", 9999, `{"allergens":{"celery":true}}`, http.StatusNotFound, "error.not_found"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := putAllergens(t, r, tt.id, tt.body)
			assert.Equal(t, tt.status, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), tt.key)
		})
	}
	assert.Equal(t, []any{}, getFood(t, r, leaf)["allergens"], "nothing was written, not even beside the unknown group")
}
