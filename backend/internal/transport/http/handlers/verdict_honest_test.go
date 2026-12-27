package handlers_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The verdict of GET /api/plan says "fits" only for a week that was judged
// and breaks no rule, and taking a meal off a day tells the energy the day is
// left with.

// withNutrition gives the edit API's Chili 500 kcal per portion (400 g of
// beans at 500 kcal / 100 g over 4 portions), the household a 2000 kcal
// target and up to three cooking times a day.
func (a *editAPI) withNutrition() {
	a.t.Helper()
	beans := a.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g, diet_class) VALUES ('Kidney beans', 'leaf', 'manual', 500, 25, 10, 75, 'vegan')`)
	a.insert(fmt.Sprintf(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (%d, %d, 400, 'g', 400)`, a.chili, beans))
	a.insert(`INSERT INTO app_settings (key, value) VALUES ('plan.max_cook_occasions_per_day', '3')`)
	_, err := a.db.Exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
	require.NoError(a.t, err)
}

// fullMonday plans Chili at Monday's breakfast, lunch and dinner (1, 1.5 and
// 1.5 portions: 2000 kcal) and returns the dinner plate.
func (a *editAPI) fullMonday() (dinnerPlate int64) {
	a.t.Helper()
	for _, m := range []struct {
		slot     int64
		portions float64
	}{{a.breakfast, 1}, {a.lunch, 1.5}, {a.dinner, 1.5}} {
		code, body := a.do(http.MethodPost, "/api/plates",
			fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":%g}]}`, mon, m.slot, a.chili, m.portions))
		require.Equal(a.t, http.StatusCreated, code, body)
		fresh, _ := issuesOf(a.t, body)
		for _, is := range fresh {
			assert.NotEqual(a.t, "kcal_below_band", is["code"], "filling a day by hand is no taking away: %v", is)
		}
		dinnerPlate = int64(body["id"].(float64))
	}
	return dinnerPlate
}

// planVerdict is the week's verdict and soft hints of GET /api/plan.
func (a *editAPI) planVerdict() (verdict map[string]any, soft []any) {
	a.t.Helper()
	code, body := a.do(http.MethodGet, "/api/plan?start=2030-01-05", "")
	require.Equal(a.t, http.StatusOK, code, body)
	verdict, ok := body["verdict"].(map[string]any)
	require.True(a.t, ok, "a week with a kcal target has a verdict: %v", body["verdict"])
	return verdict, body["soft"].([]any)
}

func TestVerdictHTTP_RemovingADinnerTellsTheDaysEnergy(t *testing.T) {
	a := newEditAPI(t)
	a.withNutrition()
	dinnerPlate := a.fullMonday()
	verdict, _ := a.planVerdict()
	require.EqualValues(t, 1, verdict["days"], "Monday is judged")

	code, body := a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", dinnerPlate), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, worse)
	var told map[string]any
	for _, is := range fresh {
		if is["code"] == "kcal_below_band" && is["date"] == mon {
			told = is
		}
	}
	require.NotNil(t, told, "the removal says what the day is left with: %v", fresh)
	assert.Equal(t, "S2", told["rule"])
	assert.Equal(t, "soft", told["severity"])
	params := told["params"].(map[string]any)
	assert.EqualValues(t, 1250, params["kcal"], "breakfast and lunch: 2.5 portions of 500 kcal")
	assert.EqualValues(t, 1800, params["band_low_kcal"])
	assert.EqualValues(t, 1, params["open_meals"], "the dinner is empty")

	verdict, soft := a.planVerdict()
	assert.Equal(t, "unjudged", verdict["state"], "a week whose planned day was not judged does not fit")
	assert.EqualValues(t, 0, verdict["days"])
	assert.EqualValues(t, 1, verdict["unjudged_days"])
	told["accepted"] = false
	assert.Contains(t, soft, told, "the board shows the hint the removal told, so it can be kept")
}

// Every way of taking the dinner off a full Monday tells what Monday is left
// with; the day the dinner lands on is being filled and tells nothing.
func TestVerdictHTTP_TakingAMealOffADayTellsItsEnergy(t *testing.T) {
	for name, edit := range map[string]func(a *editAPI, dinner int64) (int, map[string]any){
		"delete": func(a *editAPI, dinner int64) (int, map[string]any) {
			return a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", dinner), "")
		},
		"move to another day": func(a *editAPI, dinner int64) (int, map[string]any) {
			return a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move", dinner), fmt.Sprintf(`{"date":%q,"slot_id":%d}`, tue, a.dinner))
		},
		"swap with an empty cell": func(a *editAPI, dinner int64) (int, map[string]any) {
			return a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move", dinner), fmt.Sprintf(`{"date":%q,"slot_id":%d,"occupant":"swap"}`, tue, a.dinner))
		},
		"change its date": func(a *editAPI, dinner int64) (int, map[string]any) {
			return a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d", dinner), fmt.Sprintf(`{"date":%q}`, tue))
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newEditAPI(t)
			a.withNutrition()
			code, body := edit(a, a.fullMonday())
			require.Equal(t, http.StatusOK, code, body)
			fresh, _ := issuesOf(t, body)
			var told []string
			for _, is := range fresh {
				if is["code"] == "kcal_below_band" {
					told = append(told, is["date"].(string))
				}
			}
			assert.Equal(t, []string{mon}, told, "Monday lost its dinner; Tuesday got one")
		})
	}
}

// Keeping "only 1250 kcal with a meal still empty" keeps that, not the day
// it becomes: filled to 1700 kcal, still under its range, the day asks again.
func TestVerdictHTTP_KeepingAnOpenDayDoesNotKeepTheFinishedDay(t *testing.T) {
	a := newEditAPI(t)
	a.withNutrition()
	code, body := a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", a.fullMonday()), "")
	require.Equal(t, http.StatusOK, code, body)
	_, soft := a.planVerdict()
	var open map[string]any
	for _, s := range soft {
		if is := s.(map[string]any); is["code"] == "kcal_below_band" && is["date"] == mon {
			open = is
		}
	}
	require.NotNil(t, open, "the board shows the open day: %v", soft)
	code, body = a.accept("accept", open)
	require.Equal(t, http.StatusOK, code, body)
	require.Equal(t, 1, a.acceptRows())

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":0.9}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	_, soft = a.planVerdict()
	var day map[string]any
	for _, s := range soft {
		if is := s.(map[string]any); is["code"] == "kcal_below_band" && is["date"] == mon {
			day = is
		}
	}
	require.NotNil(t, day, "1700 kcal is under the 1800 kcal range: %v", soft)
	assert.NotContains(t, day["params"], "open_meals", "the day is complete")
	assert.Equal(t, false, day["accepted"], "a full day the user never kept is not kept")
	assert.Equal(t, 0, a.acceptRows(), "the open day's acceptance ended with it")
}

// Without a calorie goal the page judges nothing: no week or day verdict that
// could call a day "not judged because a meal is empty", and no energy hint.
func TestVerdictHTTP_NoCalorieGoalHasNoVerdict(t *testing.T) {
	a := newEditAPI(t)
	a.withNutrition()
	_, err := a.db.Exec(`UPDATE user_profile SET kcal_target = NULL WHERE id = 1`)
	require.NoError(t, err)
	code, body := a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", a.fullMonday()), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	for _, is := range fresh {
		assert.NotEqual(t, "kcal_below_band", is["code"])
	}
	code, body = a.do(http.MethodGet, "/api/plan?start=2030-01-05", "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Nil(t, body["verdict"], "no goal, no verdict")
	for _, d := range body["days"].([]any) {
		assert.Nil(t, d.(map[string]any)["verdict"])
	}
}

func TestVerdictHTTP_AnOpenHardBreakIsNotFits(t *testing.T) {
	a := newEditAPI(t)
	_, err := a.db.Exec(`UPDATE user_profile SET kcal_target = 2000 WHERE id = 1`)
	require.NoError(t, err)
	_, h2 := a.twoCooksOnMonday()

	verdict, _ := a.planVerdict()
	assert.Equal(t, "off", verdict["state"], "two cooking times on a one-cook day: the week does not fit")
	assert.EqualValues(t, 1, verdict["breaks"])

	code, body := a.accept("accept", h2)
	require.Equal(t, http.StatusOK, code, body)
	verdict, _ = a.planVerdict()
	assert.NotEqual(t, "off", verdict["state"], "a kept break no longer counts")
	assert.EqualValues(t, 0, verdict["breaks"])
	assert.EqualValues(t, 1, verdict["breaks_kept"])
	assert.NotEqual(t, "fits", verdict["state"], "no day is judged")
}
