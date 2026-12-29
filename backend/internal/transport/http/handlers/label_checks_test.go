package handlers_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// setupLabelChecks is a food API for a household with the restriction chips.
func setupLabelChecks(t *testing.T, chips string) (http.Handler, *sql.DB) {
	t.Helper()
	db := testhelper.NewTestDB(t)
	_, err := db.ExecContext(t.Context(), `UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, chips)
	require.NoError(t, err)
	repo := sqlite.NewFoodRepo(db)
	svc := food.NewService(repo)
	h := handlers.NewFoodHandler(svc, food.NewNutritionResolver(repo), nil)
	r := chi.NewRouter()
	r.Post("/api/foods", h.Create)
	r.Put("/api/foods/{id}/allergens", h.SetAllergens)
	r.Get("/api/foods/label-checks", handlers.NewLabelCheckHandler(svc, profile.NewService(sqlite.NewProfileRepo(db)), sqlite.NewTxRunner(db)).List)
	return r, db
}

// labelChecks lists the rows as "name: allergens <- recipes".
func labelChecks(t *testing.T, r http.Handler, query string) []string {
	t.Helper()
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/foods/label-checks"+query, nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var got struct {
		Items []struct {
			FoodID    int64 `json:"food_id"`
			Name      string
			Allergens []string
			Recipes   []struct {
				ID   int64
				Name string
			}
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.NotNil(t, got.Items, "a list, never null")
	out := []string{}
	for _, it := range got.Items {
		assert.Positive(t, it.FoodID)
		recipes := []string{}
		for _, rec := range it.Recipes {
			assert.Positive(t, rec.ID)
			recipes = append(recipes, rec.Name)
		}
		out = append(out, fmt.Sprintf("%s: %v <- %v", it.Name, it.Allergens, recipes))
	}
	return out
}

// The list holds the household's open groups only, of the ingredients that
// recipes use, those most recipes use first; the user's answer takes a group
// off it, whichever it is, and taking the answer back opens it again.
func TestLabelChecks_List(t *testing.T) {
	r, _ := setupLabelChecks(t, `["Sellerie","Milch","scharf"]`)
	rice, sausage, ketchup, bread := createLeaf(t, r, "Reis"), createLeaf(t, r, "Bratwurst"), createLeaf(t, r, "Ketchup"), createLeaf(t, r, "Toastbrot")
	createLeaf(t, r, "Salami") // in no recipe
	sauce := createRecipe(t, r, "Currysoße", ketchup)
	createRecipe(t, r, "Wurstpfanne", rice, sausage)
	createRecipe(t, r, "Currywurst", sausage, sauce)
	createRecipe(t, r, "Arme Ritter", bread)

	assert.Equal(t, []string{
		"Bratwurst: [dairy celery] <- [Currywurst Wurstpfanne]",
		"Ketchup: [celery] <- [Currysoße Currywurst]",
		"Toastbrot: [dairy] <- [Arme Ritter]",
	}, labelChecks(t, r, ""))

	require.Equal(t, http.StatusOK, putAllergens(t, r, sausage, `{"allergens":{"celery":true}}`).Code)
	require.Equal(t, http.StatusOK, putAllergens(t, r, bread, `{"allergens":{"dairy":false}}`).Code)
	assert.Equal(t, []string{
		"Bratwurst: [dairy] <- [Currywurst Wurstpfanne]",
		"Ketchup: [celery] <- [Currysoße Currywurst]",
	}, labelChecks(t, r, ""))

	require.Equal(t, http.StatusOK, putAllergens(t, r, bread, `{"allergens":{"dairy":null}}`).Code)
	assert.Contains(t, labelChecks(t, r, ""), "Toastbrot: [dairy] <- [Arme Ritter]")
}

// An archived recipe, a hidden variant among them, does not put an ingredient
// on the list; asked for itself it still says what is open in it.
func TestLabelChecks_ArchivedRecipes(t *testing.T) {
	r, db := setupLabelChecks(t, `["celery"]`)
	ketchup, sausage := createLeaf(t, r, "Ketchup"), createLeaf(t, r, "Bratwurst")
	old := createRecipe(t, r, "Alt", ketchup, sausage)
	createRecipe(t, r, "Neu", sausage)
	_, err := db.ExecContext(t.Context(), `UPDATE foods SET archived = 1 WHERE id = ?`, old)
	require.NoError(t, err)

	assert.Equal(t, []string{"Bratwurst: [celery] <- [Neu]"}, labelChecks(t, r, ""))
	assert.Equal(t, []string{"Bratwurst: [celery] <- [Alt]", "Ketchup: [celery] <- [Alt]"}, labelChecks(t, r, fmt.Sprintf("?recipe=%d", old)))
}

func TestLabelChecks_NothingListed(t *testing.T) {
	for _, chips := range []string{`[]`, `["scharf"]`} {
		r, _ := setupLabelChecks(t, chips)
		createRecipe(t, r, "Wurstpfanne", createLeaf(t, r, "Bratwurst"))
		assert.Empty(t, labelChecks(t, r, ""), chips)
	}
}

func TestLabelChecks_BadRecipe(t *testing.T) {
	r, _ := setupLabelChecks(t, `["celery"]`)
	for query, status := range map[string]int{"?recipe=abc": http.StatusBadRequest, "?recipe=-1": http.StatusBadRequest, "?recipe=99": http.StatusNotFound} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/foods/label-checks"+query, nil))
		assert.Equal(t, status, w.Code, query)
	}
}
