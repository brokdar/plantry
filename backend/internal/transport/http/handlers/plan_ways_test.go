package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// Future dates: the plate service's clock is the real one.
const (
	waysURL = "/api/plan/ways?start=2030-01-05&today=2030-01-05"
	waysDay = "2030-01-05"
)

// waysAPI is a planned week of one eater with 1800 kcal and 70 g of protein a
// day: every lunch and dinner eats a dish that is half of the day.
type waysAPI struct {
	*genAPI
	lunch int64
}

func newWaysAPI(t *testing.T) *waysAPI {
	t.Helper()
	a := &waysAPI{genAPI: newGenAPI(t)}
	require.NoError(t, a.db.QueryRow(`SELECT id FROM time_slots WHERE name_key = 'slot.lunch'`).Scan(&a.lunch))
	a.exec(`UPDATE user_profile SET kcal_target = 1800, weight_kg = 70 WHERE id = 1`)
	require.NoError(t, testsvc.Settings(a.db).Set(context.Background(), "plan.max_cook_occasions_per_day", "2"))
	return a
}

// dish adds a recipe with kcal and protein a portion, a third of it from fat.
func (a *waysAPI) dish(name, role string, kcal, protein float64) int64 {
	leaf := a.insert(fmt.Sprintf(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g, fiber_100g, diet_class) VALUES ('%s base', 'leaf', 'manual', %f, %f, %f, %f, 3, 'vegan')`,
		name, kcal/4, protein/4, kcal*0.3/9/4, (kcal*0.7-protein*4)/4/4))
	id := a.insert(fmt.Sprintf(`INSERT INTO foods (name, kind, role, reference_portions, prep_minutes, cook_minutes, diet_class) VALUES ('%s', 'composed', '%s', 4, 5, 10, 'vegan')`, name, role))
	a.exec(fmt.Sprintf(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (%d, %d, 1600, 'g', 1600)`, id, leaf))
	return id
}

// week plans the seven days: Saturday eats sat (and side with its dinner),
// every other day its own dish.
func (a *waysAPI) week(sat, side int64) {
	a.t.Helper()
	for i := range 7 {
		date := time.Date(2030, 1, 5+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		id := sat
		if i > 0 {
			id = a.dish(fmt.Sprintf("Dish %d", i), "main", 900, 37.5)
		}
		for _, slot := range []int64{a.lunch, a.dinner} {
			comps := fmt.Sprintf(`{"food_id":%d,"portions":1}`, id)
			if i == 0 && side > 0 && slot == a.dinner {
				comps += fmt.Sprintf(`,{"food_id":%d,"portions":1}`, side)
			}
			code, body := a.do(http.MethodPost, "/api/plates", fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[%s]}`, date, slot, comps))
			require.Equal(a.t, http.StatusCreated, code, body)
		}
	}
	a.exec(`UPDATE plates SET state = 'draft'`)
	a.exec(`UPDATE cook_sessions SET state = 'draft'`)
}

func (a *waysAPI) help() planning.WeekHelp {
	a.t.Helper()
	code, body := a.do(http.MethodPost, waysURL, "")
	require.Equal(a.t, http.StatusOK, code, body)
	raw, err := json.Marshal(body)
	require.NoError(a.t, err)
	var h planning.WeekHelp
	require.NoError(a.t, json.Unmarshal(raw, &h))
	return h
}

// apply saves w with the calls the plan page makes for its ops.
func (a *waysAPI) apply(w planning.WeekWay) {
	a.t.Helper()
	for _, op := range w.Ops {
		in := map[string]any{"cook_at": op.CookAt}
		if op.Portions != nil {
			in["portions"] = *op.Portions
		} else {
			in["amount"], in["unit"] = *op.Amount, op.Unit
		}
		method, url := http.MethodPost, fmt.Sprintf("/api/plates/%d/components", w.PlateID)
		switch op.Op {
		case "set_quantity":
			method, url = http.MethodPut, fmt.Sprintf("%s/%d", url, *op.PlateComponentID)
		case "add":
			in["food_id"], in["cook_session_id"] = op.FoodID, op.SessionID
		case "swap", "replace":
			url = fmt.Sprintf("/api/plates/%d/replace", w.PlateID)
			in["food_id"], in["plate_component_id"], in["session_id"] = op.FoodID, *op.PlateComponentID, op.SessionID
		default:
			require.Fail(a.t, "op the page cannot apply", op.Op)
		}
		raw, err := json.Marshal(in)
		require.NoError(a.t, err)
		code, body := a.do(method, url, string(raw))
		require.Less(a.t, code, 300, "%s %s %s: %v", method, url, raw, body)
	}
}

// judge is the saved week as the board judges it.
func (a *waysAPI) judge() (planning.Evaluation, planning.WeekVerdict, map[string]planning.Verdict) {
	a.t.Helper()
	start := time.Date(2030, 1, 5, 0, 0, 0, 0, time.UTC)
	st, err := testsvc.PlanState(a.db)(context.Background(), window.Window{Start: start, End: start.AddDate(0, 0, 6)}, start)
	require.NoError(a.t, err)
	ev := planning.Evaluate(st, planning.WindowTarget(st))
	week, days := planning.Verdicts(ev, planning.PolicyOf(st.Profile), nil)
	return ev, week, days
}

// POST /api/plan/ways writes nothing, and each kind of way, saved through the
// plate endpoints, brings its day into range and opens nothing.
func TestPlanWaysHTTP_TheSaveHolds(t *testing.T) {
	for _, c := range []struct {
		kind string
		plan func(a *waysAPI)
	}{
		{planning.WeekWayPortion, func(a *waysAPI) { a.week(a.dish("Light", "main", 750, 37.5), 0) }},
		{planning.WeekWayAdd, func(a *waysAPI) {
			a.exec(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g, fiber_100g, diet_class, role, no_cook) VALUES ('Quark', 'leaf', 'manual', 63, 11, 0.2, 4, 0, 'vegetarian', 'side_protein', 1)`)
			a.week(a.dish("Lean", "main", 900, 28), 0)
		}},
		{planning.WeekWayMain, func(a *waysAPI) {
			a.dish("Roast", "main", 900, 60)
			a.week(a.dish("Lean", "main", 900, 28), 0)
		}},
		{planning.WeekWaySide, func(a *waysAPI) {
			a.dish("Beans", "side_starch", 200, 14)
			a.week(a.dish("Lean", "main", 800, 28), a.dish("Rice", "side_starch", 200, 5))
		}},
	} {
		t.Run(c.kind, func(t *testing.T) {
			a := newWaysAPI(t)
			c.plan(a)
			before, _, days := a.judge()
			require.Equal(t, planning.VerdictOff, days[waysDay].State)

			h := a.help()
			require.Len(t, h.Ways, 1)
			w := h.Ways[0]
			assert.Equal(t, []string{c.kind, waysDay}, []string{w.Kind, w.Date})
			same, _, _ := a.judge()
			assert.Equal(t, before, same, "asking writes nothing")

			a.apply(w)
			after, week, days := a.judge()
			assert.Equal(t, planning.VerdictFits, days[waysDay].State, "%+v", days[waysDay])
			assert.Equal(t, w.WeekStateAfter, week.State)
			assert.InDelta(t, w.DayAfter.Kcal, days[waysDay].Figures[0].Value, 1)
			assert.InDelta(t, w.DayAfter.ProteinG, days[waysDay].Figures[1].Value, 0.1)
			diff := planning.DiffIssues(before.Issues, after.Issues)
			assert.Empty(t, diff.New)
			assert.Empty(t, diff.Worsened)
			assert.Empty(t, a.help().Ways)
		})
	}
}

func TestPlanWaysHTTP(t *testing.T) {
	a := newGenAPI(t)
	code, body := a.do(http.MethodPost, "/api/plan/ways?start=2026-11-07&today=2026-11-06", "")
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, map[string]any{"ways": []any{}, "causes": []any{}}, body, "nothing to say of a week without a plan")

	for name, url := range map[string]string{
		"bad start":                "/api/plan/ways?start=nope",
		"start not a shopping day": "/api/plan/ways?start=2026-11-08",
	} {
		t.Run(name, func(t *testing.T) {
			code, body := a.do(http.MethodPost, url, "")
			assert.Equal(t, http.StatusBadRequest, code)
			assert.Equal(t, "error.plan.invalid_start", body["message_key"])
		})
	}
	code, _ = a.do(http.MethodPost, "/api/plan/ways?start=2026-11-07&today=nope", "")
	assert.Equal(t, http.StatusBadRequest, code)
}
