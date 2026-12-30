package handlers_test

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
	transport "github.com/jaltszeimer/plantry/backend/internal/transport/http"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

func newRulesAPI(t *testing.T) *planAPI {
	t.Helper()
	db := testhelper.NewTestDB(t)
	a := &planAPI{t: t, db: db}
	a.router = transport.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), http.NotFoundHandler(), transport.Handlers{
		FoodRules: handlers.NewFoodRuleHandler(testsvc.FoodRules(db), testsvc.PlanningDeps(db).Builder.RuleDishes, time.Now),
	})
	a.dinner = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 2, 1)`)
	a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Linsencurry', 'composed', 'main', 4, 'vegan')`)
	a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Linsensalat', 'composed', 'side_veg', 4, 'vegan')`)
	pan := a.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Sunday pan', 'composed', 'main', 2)`)
	salmon := a.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES ('Lachs', 'leaf', 'manual', 200, 20, 13, 0)`)
	a.insert(fmt.Sprintf(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (%d, %d, 300, 'g', 300)`, pan, salmon))
	return a
}

// The list is saved and read back as a whole, with the dishes each rule means.
func TestFoodRules_SaveAndRead(t *testing.T) {
	a := newRulesAPI(t)
	code, body := a.do(http.MethodGet, "/api/food-rules", "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []any{}, body["items"])

	list := fmt.Sprintf(`{"items":[
		{"weekdays":["fri"],"slot_id":null,"rule":"never","food":"Fisch"},
		{"weekdays":[],"slot_id":%d,"rule":"want","food":"Linsen"},
		{"rule":"never","food":"Koriander"},
		{"rule":"never","food":"Linsensalat"}]}`, a.dinner)
	want := []any{
		map[string]any{"weekdays": []any{"fri"}, "slot_id": nil, "rule": "never", "food": "fish", "dishes": 1.0},
		map[string]any{"weekdays": []any{}, "slot_id": float64(a.dinner), "rule": "want", "food": "Linsen", "dishes": 1.0},
		map[string]any{"weekdays": []any{}, "slot_id": nil, "rule": "never", "food": "Koriander", "dishes": 0.0},
		map[string]any{"weekdays": []any{}, "slot_id": nil, "rule": "never", "food": "Linsensalat", "dishes": 1.0}, // a side
	}
	code, body = a.do(http.MethodPut, "/api/food-rules", list)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, want, body["items"])
	_, body = a.do(http.MethodGet, "/api/food-rules", "")
	assert.Equal(t, want, body["items"])

	code, body = a.do(http.MethodPut, "/api/food-rules", `{"items":[]}`)
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, []any{}, body["items"])
}

// A want counts only the dishes that can be the main of one of its meals: a
// breakfast dish is none for the lunches and dinners.
func TestFoodRules_AWantCountsWhatItsMealsCanHold(t *testing.T) {
	a := newRulesAPI(t)
	breakfast := a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active, kind) VALUES ('slot.breakfast', 'coffee', 1, 1, 'light')`)
	a.insert(`INSERT INTO foods (name, kind, role, reference_portions) VALUES ('Porridge', 'composed', 'standalone', 2)`)
	for _, c := range []struct {
		rule   string
		dishes float64
	}{
		{`{"rule":"want","food":"Porridge"}`, 0},
		{fmt.Sprintf(`{"rule":"want","food":"Porridge","slot_id":%d}`, a.dinner), 0},
		{fmt.Sprintf(`{"rule":"want","food":"Porridge","slot_id":%d}`, breakfast), 1},
		{`{"rule":"never","food":"Porridge"}`, 1},
	} {
		code, body := a.do(http.MethodPut, "/api/food-rules", `{"items":[`+c.rule+`]}`)
		require.Equal(t, http.StatusOK, code, body)
		assert.Equal(t, c.dishes, body["items"].([]any)[0].(map[string]any)["dishes"], c.rule)
	}
}

// A list with one wrong rule is refused as a whole, with the key and the number
// of the rule.
func TestFoodRules_Refused(t *testing.T) {
	a := newRulesAPI(t)
	_, stored := a.do(http.MethodPut, "/api/food-rules", `{"items":[{"rule":"never","food":"nuts"}]}`)
	rule := func(s string) string { return `{"items":[{"rule":"never","food":"meat"},` + s + `]}` }
	for _, c := range []struct {
		body, key string
		params    any
	}{
		{`{"items":[` + strings.TrimSuffix(strings.Repeat(`{"rule":"never","food":"x"},`, 21), ",") + `]}`, "error.food_rule.too_many", nil},
		{rule(`{"rule":"never","food":"fish","weekdays":["Freitag"]}`), "error.food_rule.invalid_day", map[string]any{"rule": "2"}},
		{rule(`{"rule":"never","food":"fish","slot_id":99}`), "error.food_rule.slot_unknown", map[string]any{"rule": "2"}},
		{rule(`{"rule":"never","food":"fish","slot_id":0}`), "error.food_rule.slot_unknown", map[string]any{"rule": "2"}},
		{rule(`{"rule":"never","food":""}`), "error.food_rule.invalid_food", map[string]any{"rule": "2"}},
		{rule(`{"rule":"never","food":"Fleisch"}`), "error.food_rule.duplicate", map[string]any{"rule": "2", "other": "1"}},
		{rule(`{"rule":"want","food":"meat","weekdays":["fri"]}`), "error.food_rule.clash", map[string]any{"rule": "2", "other": "1"}},
		{rule(`{"rule":"maybe","food":"fish"}`), "error.invalid_body", nil},
		{`{}`, "error.invalid_body", nil},
		{`[`, "error.invalid_body", nil},
	} {
		code, body := a.do(http.MethodPut, "/api/food-rules", c.body)
		assert.Equal(t, http.StatusBadRequest, code, c.key)
		assert.Equal(t, c.key, body["message_key"], body)
		assert.Equal(t, c.params, body["params"], c.key)
	}
	_, now := a.do(http.MethodGet, "/api/food-rules", "")
	assert.Equal(t, stored, now)
}

// A dish a standing rule keeps off the meal: the edit is saved and says so, the
// board names the rule in both languages, Keep accepts it, the alternatives list
// such a dish as blocked, and another meal of another day is free.
func TestEditIssues_AMealAgainstAFoodRuleIsReportedAndKeepable(t *testing.T) {
	a := newEditAPI(t)
	a.exec(`INSERT INTO food_rules (position, weekdays, slot_id, want, food) VALUES (0, 'mon,wed', ?, 0, 'fish')`, a.dinner)
	a.exec(`INSERT INTO food_rules (position, weekdays, want, food) VALUES (1, 'mon', 0, 'Fischstäbchen')`)
	salmon, _ := a.householdDish("Ofenlachs", "Lachs")
	a.exec(`UPDATE foods SET diet_class = 'pescetarian' WHERE id = ?`, salmon)
	params := map[string]any{"food_id": float64(salmon), "name": "Ofenlachs", "food_rule": "no fish (dinner, Mon, Wed)", "food_rule_de": "kein Fisch (Abendessen, Mo, Mi)"}

	id, fresh := a.placeOn(mon, a.dinner, salmon)
	require.Len(t, fresh, 1, "%v", fresh)
	assert.Equal(t, map[string]any{
		"rule": "H5", "code": "food_rule", "severity": "violation", "date": mon,
		"slot_id": float64(a.dinner), "plate_id": float64(id), "params": params,
	}, fresh[0])
	_, other := a.placeOn(tue, a.dinner, salmon)
	assert.Empty(t, other, "Tuesday has no rule")

	code, body := a.accept("accept", fresh[0])
	require.Equal(t, http.StatusOK, code, body)
	board := a.boardIssues()
	require.Len(t, board, 1)
	assert.Equal(t, true, board[0].(map[string]any)["accepted"])

	chili, fresh := a.placeOn(wedDay, a.dinner, a.chili)
	require.Empty(t, fresh)
	clean, blocked := a.blockedDishes(chili, "2030-01-05")
	for _, c := range clean {
		assert.NotEqual(t, float64(salmon), c.(map[string]any)["food_id"])
	}
	require.NotNil(t, blocked[salmon], "%v", blocked)
	assert.Equal(t, params, blocked[salmon]["breaks"].([]any)[0].(map[string]any)["params"])

	a.exec(`UPDATE food_rules SET weekdays = 'mon', food = 'Lachs'`)
	board = a.boardIssues()
	require.Len(t, board, 2, "two rules on one meal are two issues: %v", board)
	assert.NotEqual(t, true, board[0].(map[string]any)["accepted"], "a changed rule asks again")
}
