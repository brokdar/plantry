package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// What the household must not eat is a hard rule of the plan (H5): a dish
// holding an allergen its "Allergies and restrictions" chips name, in English
// or German, and a dish holding a never item. A hand edit placing one says so
// on the meal, with the ingredient; Keep accepts it, the alternatives list it
// as blocked with that reason.

// householdDish adds a recipe of one ingredient, a new leaf named ingredient,
// and returns the recipe and the leaf.
func (a *editAPI) householdDish(name, ingredient string) (recipe, leaf int64) {
	a.t.Helper()
	insert := func(q string, args ...any) int64 {
		res, err := a.db.Exec(q, args...)
		require.NoError(a.t, err)
		id, err := res.LastInsertId()
		require.NoError(a.t, err)
		return id
	}
	recipe = insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES (?, 'composed', 'main', 2, 'vegetarian')`, name)
	leaf = insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', 200, 10, 10, 15)`, ingredient)
	insert(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 200, 'g', 200)`, recipe, leaf)
	return recipe, leaf
}

func (a *editAPI) restrictions(chips string) {
	a.t.Helper()
	_, err := a.db.Exec(`UPDATE user_profile SET dietary_restrictions = ? WHERE id = 1`, chips)
	require.NoError(a.t, err)
}

// placeOn plans food on the cell and returns the plate id and the issues the
// edit opened.
func (a *editAPI) placeOn(date string, slot, food int64) (int64, []map[string]any) {
	a.t.Helper()
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, date, slot, food))
	require.Equal(a.t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(a.t, body)
	assert.Empty(a.t, worse)
	return int64(body["id"].(float64)), fresh
}

func TestEditIssues_AllergenDishNamesTheMealAndTheIngredient(t *testing.T) {
	for _, tc := range []struct{ chip, dish, ingredient, allergen string }{
		{"peanuts", "Satay", "Erdnussbutter", "peanut"},
		{"Erdnüsse", "Satay", "Peanut butter", "peanut"},
		{"Milch", "Milchreis", "Vollmilch", "dairy"},
		{"lactose intolerance", "Gratin", "Sahne", "lactose"},
	} {
		t.Run(tc.chip, func(t *testing.T) {
			a := newEditAPI(t)
			a.restrictions(fmt.Sprintf(`[%q, "no pork"]`, tc.chip))
			dish, _ := a.householdDish(tc.dish, tc.ingredient)

			id, fresh := a.placeOn(mon, a.dinner, dish)
			require.Len(t, fresh, 1, "%v", fresh)
			assert.Equal(t, map[string]any{
				"rule": "H5", "code": "allergen", "severity": "violation", "date": mon,
				"slot_id": float64(a.dinner), "plate_id": float64(id),
				"params": map[string]any{
					"food_id": float64(dish), "name": tc.dish, "allergen": tc.allergen,
					"ingredient": tc.ingredient, "restriction": tc.chip,
				},
			}, fresh[0])
			assert.Len(t, a.boardIssues(), 1, "the board shows it on the meal")
		})
	}
}

// A plant milk is no milk, and a chip that names no allergen ("no pork")
// stays free text: neither opens anything.
func TestEditIssues_PlantMilkAndAnUnknownChipOpenNothing(t *testing.T) {
	a := newEditAPI(t)
	a.restrictions(`["Milch", "no pork"]`)
	oats, _ := a.householdDish("Porridge", "Hafermilch")
	_, fresh := a.placeOn(mon, a.dinner, oats)
	assert.Empty(t, fresh)

	b := newEditAPI(t)
	b.restrictions(`["no pork", "spicy"]`)
	satay, _ := b.householdDish("Satay", "Erdnussbutter")
	_, fresh = b.placeOn(mon, b.dinner, satay)
	assert.Empty(t, fresh, "no chip names peanuts")
}

func TestEditIssues_NeverFoodNamesTheMealAndTheItem(t *testing.T) {
	a := newEditAPI(t)
	bowl, tofu := a.householdDish("Tofu bowl", "Tofu")
	a.insert(fmt.Sprintf(`INSERT INTO never_items (food_id) VALUES (%d)`, tofu))

	id, fresh := a.placeOn(mon, a.dinner, bowl)
	require.Len(t, fresh, 1, "%v", fresh)
	assert.Equal(t, map[string]any{
		"rule": "H5", "code": "never_food", "severity": "violation", "date": mon,
		"slot_id": float64(a.dinner), "plate_id": float64(id),
		"params": map[string]any{"food_id": float64(bowl), "name": "Tofu bowl", "never": "Tofu"},
	}, fresh[0])
}

// Keep accepts the break of the meal: the board shows it kept, the same dish
// on another meal asks again.
func TestPlanAccept_AnAllergenBreakIsKeptPerMeal(t *testing.T) {
	a := newEditAPI(t)
	a.restrictions(`["peanuts"]`)
	satay, _ := a.householdDish("Satay", "Erdnussbutter")
	_, fresh := a.placeOn(mon, a.dinner, satay)
	require.Len(t, fresh, 1)

	code, body := a.accept("accept", fresh[0])
	require.Equal(t, http.StatusOK, code, body)
	board := a.boardIssues()
	require.Len(t, board, 1)
	assert.Equal(t, true, board[0].(map[string]any)["accepted"])

	_, fresh = a.placeOn(tue, a.dinner, satay)
	require.Len(t, fresh, 1, "another meal asks again: %v", fresh)
	assert.Equal(t, tue, fresh[0]["date"])
}

// The week's verdict counts an open allergen or never-food break as a break
// ("off", never "fits") and a kept one as kept.
func TestVerdictHTTP_AHouseholdBreakIsOffUntilKept(t *testing.T) {
	for _, code := range []string{"allergen", "never_food"} {
		t.Run(code, func(t *testing.T) {
			a := newEditAPI(t)
			_, err := a.db.Exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
			require.NoError(t, err)
			a.restrictions(`["Milch"]`)
			dish, _ := a.householdDish("Gratin", "Sahne")
			if code == "never_food" {
				bowl, tofu := a.householdDish("Tofu bowl", "Tofu")
				a.insert(fmt.Sprintf(`INSERT INTO never_items (food_id) VALUES (%d)`, tofu))
				dish = bowl
			}
			_, fresh := a.placeOn(mon, a.dinner, dish)
			require.Len(t, fresh, 1, "%v", fresh)
			require.Equal(t, code, fresh[0]["code"])

			verdict, _ := a.planVerdict()
			assert.Equal(t, "off", verdict["state"], "an open %s break: the week does not fit", code)
			assert.EqualValues(t, 1, verdict["breaks"])

			status, body := a.accept("accept", fresh[0])
			require.Equal(t, http.StatusOK, status, body)
			verdict, _ = a.planVerdict()
			assert.EqualValues(t, 0, verdict["breaks"])
			assert.EqualValues(t, 1, verdict["breaks_kept"])
			assert.NotEqual(t, "fits", verdict["state"], "a kept break is kept, not fine")
		})
	}
}

// The alternatives of a meal list a dish holding a listed allergen or a never
// item as blocked, with the rule it breaks; the clean list has neither.
func TestPlanAlternatives_BlockTheHouseholdsAllergensAndNeverItems(t *testing.T) {
	a := newEditAPI(t)
	a.restrictions(`["Erdnüsse"]`)
	satay, _ := a.householdDish("Satay", "Erdnussbutter")
	bowl, tofu := a.householdDish("Tofu bowl", "Tofu")
	a.insert(fmt.Sprintf(`INSERT INTO never_items (food_id) VALUES (%d)`, tofu))
	id, fresh := a.placeOn(mon, a.dinner, a.chili)
	require.Empty(t, fresh)

	clean, blocked := a.blockedDishes(id, "2030-01-05")
	for _, c := range clean {
		assert.NotContains(t, []float64{float64(satay), float64(bowl)}, c.(map[string]any)["food_id"])
	}
	for dish, code := range map[int64]string{satay: "allergen", bowl: "never_food"} {
		alt := blocked[dish]
		require.NotNil(t, alt, "%d is listed as blocked: %v", dish, blocked)
		breaks := alt["breaks"].([]any)
		require.Len(t, breaks, 1)
		assert.Equal(t, code, breaks[0].(map[string]any)["code"])
	}
}

// The user's word on an ingredient counts at once in the saved week and in
// the next edit: "Ketchup holds celery" opens the break on the planned meal
// and blocks the dish as an alternative, clearing it takes both back; "this
// broth holds no celery" closes the break its name opened. No meal is deleted
// or changed by it.
func TestEditIssues_TheUsersWordOnAnIngredientCountsAtOnce(t *testing.T) {
	a := newEditAPI(t)
	a.restrictions(`["Sellerie"]`)
	fries, ketchup := a.householdDish("Pommes", "Ketchup")
	soup, broth := a.householdDish("Kartoffelsuppe", "Gemüsebrühe")
	say := func(leaf int64, word string) {
		t.Helper()
		code, body := a.do(http.MethodPut, fmt.Sprintf("/api/foods/%d/allergens", leaf), `{"allergens":{"celery":`+word+`}}`)
		require.Equal(t, http.StatusOK, code, body)
	}
	plate, fresh := a.placeOn(mon, a.dinner, fries)
	require.Empty(t, fresh, "ketchup names no celery")
	require.Empty(t, a.boardIssues())

	say(ketchup, "true")
	board := a.boardIssues()
	require.Len(t, board, 1)
	is := board[0].(map[string]any)
	assert.Equal(t, "allergen", is["code"])
	assert.EqualValues(t, plate, is["plate_id"])
	assert.Equal(t, "Ketchup", is["params"].(map[string]any)["ingredient"])
	_, fresh = a.placeOn(tue, a.dinner, fries)
	require.Len(t, fresh, 1, "the hand edit reports it")
	assert.Equal(t, "allergen", fresh[0]["code"])
	other, _ := a.placeOn("2030-01-09", a.dinner, a.chili)
	_, blocked := a.blockedDishes(other, "2030-01-05")
	assert.NotNil(t, blocked[fries], "an alternative with the word is blocked")
	assert.NotNil(t, blocked[soup], "so is one read from the name")

	say(ketchup, "null")
	assert.Empty(t, a.boardIssues(), "both meals are still planned and clean again")
	_, fresh = a.placeOn("2030-01-10", a.dinner, soup)
	require.Len(t, fresh, 1, "%v", fresh)
	say(broth, "false")
	assert.Empty(t, a.boardIssues(), "the user says this broth holds none")
}
