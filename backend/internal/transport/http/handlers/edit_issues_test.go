package handlers_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/preset"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
	transport "github.com/jaltszeimer/plantry/backend/internal/transport/http"
	"github.com/jaltszeimer/plantry/backend/internal/transport/http/handlers"
)

// A hand edit reports the rules it breaks (`issues` of the write response).
// The household cooks once a day (plan.max_cook_occasions_per_day = 1, the
// default), so a second cooking time on a day is H2. Mon is 2030-01-07.

const (
	mon = "2030-01-07"
	tue = "2030-01-08"
)

type editAPI struct {
	*planAPI
	breakfast, soup int64
}

// issueView is the reader handlers.NewEditCheck takes.
type issueView interface {
	WindowIssues(ctx context.Context, dates []time.Time, today time.Time) (map[time.Time][]planning.Issue, error)
	PlateDays(ctx context.Context, dates []time.Time) (map[string]int, error)
}

func newEditAPI(t *testing.T) *editAPI {
	t.Helper()
	return newEditAPIWith(t, nil)
}

// newEditAPIWith checks through view; nil is the board's own read model.
func newEditAPIWith(t *testing.T, view issueView) *editAPI {
	t.Helper()
	db := testhelper.NewTestDB(t)
	plates, avail := testsvc.Plan(db)
	if view == nil {
		view = testsvc.PlanView(db)
	}
	accepts := testsvc.PlanAccept(db)
	check := handlers.NewEditCheck(view, time.Now).WithAccepted(accepts)
	a := &editAPI{planAPI: &planAPI{t: t, db: db}}
	a.router = transport.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), http.NotFoundHandler(), transport.Handlers{
		Plates:       handlers.NewPlateHandler(plates).WithEditCheck(check),
		CookSessions: handlers.NewCookSessionHandler(plates).WithEditCheck(check),
		PlanWrite:    handlers.NewPlanWriteHandler(plates).WithEditCheck(check),
		Availability: handlers.NewAvailabilityHandler(avail).WithEditCheck(check),
		PlanRead:     handlers.NewPlanReadHandler(testsvc.PlanView(db)),
		PlanAccept:   handlers.NewPlanAcceptHandler(accepts, time.Now),
		PlanGenerate: handlers.NewPlanGenerateHandler(planning.NewService(testsvc.PlanningDeps(db))),
		Foods:        handlers.NewFoodHandler(food.NewService(sqlite.NewFoodRepo(db)), food.NewNutritionResolver(sqlite.NewFoodRepo(db)), nil),
	})
	a.breakfast = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.breakfast', 'egg', 0, 1)`)
	a.lunch = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.lunch', 'sun', 1, 1)`)
	a.dinner = a.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 2, 1)`)
	a.insert(`INSERT INTO app_settings (key, value) VALUES ('plan.shopping_day', '5')`) // weeks start on Sat 2030-01-05
	// A diet class each, so no food opens an "unknown diet" warning.
	a.chili = a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Chili', 'composed', 'main', 4, 'vegan')`)
	a.curry = a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Curry', 'composed', 'main', 2, 'vegan')`)
	a.soup = a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Soup', 'composed', 'main', 2, 'vegan')`)
	_, err := db.Exec(`UPDATE user_profile SET household_portions = 2 WHERE id = 1`)
	require.NoError(t, err)
	return a
}

// issuesOf reads a write response's `issues` and requires the check to have
// run.
func issuesOf(t *testing.T, body map[string]any) (fresh, worse []map[string]any) {
	t.Helper()
	is, ok := body["issues"].(map[string]any)
	require.True(t, ok, "the response carries issues: %v", body)
	require.Equal(t, true, is["checked"])
	list := func(key string) []map[string]any {
		raw, ok := is[key].([]any)
		require.True(t, ok, "issues.%s is a list, never null", key)
		out := make([]map[string]any, len(raw))
		for i, it := range raw {
			out[i] = it.(map[string]any)
		}
		return out
	}
	return list("new"), list("worsened")
}

// requireH2 requires list to be exactly the day's "too many cooking times"
// in the shape GET /api/plan sends.
func requireH2(t *testing.T, list []map[string]any, date string, count int) {
	t.Helper()
	require.Len(t, list, 1, "%v", list)
	assert.Equal(t, map[string]any{
		"rule": "H2", "code": "too_many_cook_occasions", "severity": "violation", "date": date,
		"params": map[string]any{"count": float64(count), "max": float64(1)},
	}, list[0])
}

// boardIssues are the issues GET /api/plan shows for the test's week.
func (a *editAPI) boardIssues() []any {
	a.t.Helper()
	code, body := a.do(http.MethodGet, "/api/plan?start=2030-01-05", "")
	require.Equal(a.t, http.StatusOK, code, body)
	return body["issues"].([]any)
}

// chiliBatch plans Chili on Mon dinner with its leftovers on Tue dinner and
// Curry on Tue lunch: one cooking time a day. Taking Chili off Mon moves its
// cook to Tue dinner (R1), the second cooking time of Tue.
func (a *editAPI) chiliBatch() (monPlate int64) {
	a.t.Helper()
	monPlate, _ = a.plateOn(mon, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", monPlate),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, tue, a.dinner))
	require.Equal(a.t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(a.t, body)
	require.Empty(a.t, fresh, "leftovers add no cooking time")
	require.Empty(a.t, worse)
	a.plateOn(tue, a.lunch, a.curry)
	require.Empty(a.t, a.boardIssues())
	return monPlate
}

func TestEditIssues_AddOpensH2(t *testing.T) {
	a := newEditAPI(t)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "the day's first cooking time breaks nothing")
	assert.Empty(t, worse)

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.lunch, a.curry))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse = issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Empty(t, worse)
	assert.Len(t, a.boardIssues(), 1, "the edit is saved and the board shows the same issue")
}

func TestEditIssues_AddComponentCookedElsewhereOpensH2(t *testing.T) {
	a := newEditAPI(t)
	id, _ := a.plateOn(mon, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/components", id),
		fmt.Sprintf(`{"food_id":%d,"portions":1,"cook_at":{"date":%q,"slot_id":%d}}`, a.curry, mon, a.lunch))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
}

func TestEditIssues_NeutralEditReportsNothing(t *testing.T) {
	a := newEditAPI(t)
	id, _ := a.plateOn(mon, a.dinner, a.chili)
	comp := a.plateComponent(id)

	for name, call := range map[string]func() (int, map[string]any){
		"note": func() (int, map[string]any) {
			return a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d", id), `{"note":"with rice"}`)
		},
		"quantity": func() (int, map[string]any) {
			return a.do(http.MethodPut, fmt.Sprintf("/api/plates/%d/components/%d", id, comp), `{"portions":1.5}`)
		},
		"pin": func() (int, map[string]any) {
			return a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/confirm", id), "")
		},
	} {
		code, body := call()
		require.Equal(t, http.StatusOK, code, "%s: %v", name, body)
		fresh, worse := issuesOf(t, body)
		assert.Empty(t, fresh, name)
		assert.Empty(t, worse, name)
	}
}

func (a *editAPI) plateComponent(plateID int64) int64 {
	a.t.Helper()
	code, body := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", plateID), "")
	require.Equal(a.t, http.StatusOK, code, body)
	return int64(body["components"].([]any)[0].(map[string]any)["id"].(float64))
}

func TestEditIssues_ReplaceThatMovesACookOpensH2(t *testing.T) {
	a := newEditAPI(t)
	id := a.chiliBatch()
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/replace", id),
		fmt.Sprintf(`{"position":"main","food_id":%d}`, a.soup))
	require.Equal(t, http.StatusOK, code, body)
	require.NotEmpty(t, body["also_changed"], "the Chili cook moved to Tuesday")
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse)
}

func TestEditIssues_DeleteThatMovesACookOpensH2(t *testing.T) {
	a := newEditAPI(t)
	id := a.chiliBatch()
	code, body := a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", id), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse, "an emptied cell is the edit, not a rule it broke")
}

func TestEditIssues_MoveOpensH2AndDryRunSavesNothing(t *testing.T) {
	a := newEditAPI(t)
	a.plateOn(mon, a.dinner, a.chili)
	id, _ := a.plateOn(tue, a.lunch, a.curry)
	move := fmt.Sprintf(`{"date":%q,"slot_id":%d}`, mon, a.lunch)

	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move?dry_run=1", id), move)
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	_, plate := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", id), "")
	assert.Equal(t, tue, plate["date"], "a dry run moves nothing")
	assert.Empty(t, a.boardIssues(), "and opens nothing")

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move", id), move)
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, mon, 2)
	assert.Empty(t, worse)
	assert.Len(t, a.boardIssues(), 1)
}

func TestEditIssues_AwayThatMovesACookOpensH2(t *testing.T) {
	a := newEditAPI(t)
	a.chiliBatch()
	away := fmt.Sprintf(`{"date":%q}`, mon)

	code, body := a.do(http.MethodPost, "/api/availability/away?today=2030-01-06&dry_run=1", away)
	require.Equal(t, http.StatusOK, code, body)
	fresh, _ := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, a.boardIssues(), "a dry run opens nothing")

	code, body = a.do(http.MethodPost, "/api/availability/away?today=2030-01-06", away)
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
	assert.Empty(t, worse)

	// Back home: the cell override goes, the cook stays where it moved.
	code, body = a.do(http.MethodDelete, fmt.Sprintf("/api/availability/%s/%d", mon, a.dinner), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse = issuesOf(t, body)
	assert.Empty(t, fresh)
	assert.Empty(t, worse)
}

func TestEditIssues_AThirdCookingTimeIsWorsened(t *testing.T) {
	a := newEditAPI(t)
	a.plateOn(mon, a.dinner, a.chili)
	a.plateOn(mon, a.lunch, a.curry)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, a.soup))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "the day was over its cooking times before")
	requireH2(t, worse, mon, 3)
}

// A meal made without heat (a cooking time of 0) takes no cooking time: put
// on a day that already cooks once, it is no break. The same recipe without
// that time is one.
func TestEditIssues_AMealMadeWithoutHeatOnAFullCookingDayIsNoBreak(t *testing.T) {
	a := newEditAPI(t)
	muesli := a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class, prep_minutes, cook_minutes) VALUES ('Muesli', 'composed', 'standalone', 1, 'vegan', 5, 0)`)
	porridge := a.insert(`INSERT INTO foods (name, kind, role, reference_portions, diet_class) VALUES ('Porridge', 'composed', 'standalone', 1, 'vegan')`)
	a.plateOn(mon, a.dinner, a.chili)
	a.plateOn(tue, a.dinner, a.chili)

	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.breakfast, muesli))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, worse := issuesOf(t, body)
	assert.Empty(t, fresh, "muesli needs no cooking time")
	assert.Empty(t, worse)
	for _, is := range a.boardIssues() {
		assert.NotEqual(t, "too_many_cook_occasions", is.(map[string]any)["code"])
	}

	code, body = a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, tue, a.breakfast, porridge))
	require.Equal(t, http.StatusCreated, code, body)
	fresh, _ = issuesOf(t, body)
	requireH2(t, fresh, tue, 2)
}

// A handler without the check (tests) answers as before: no `issues`.
func TestEditIssues_WithoutCheckHasNoIssues(t *testing.T) {
	a := newMealAPI(t)
	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	assert.NotContains(t, body, "issues")
}

// A batch cooked on the last day of a plan week with its leftovers in the
// next one: taking the cooking meal away moves the cook into the next week,
// and the check reads that week too.
func TestEditIssues_DeleteThatMovesACookIntoTheNextWeekOpensH2(t *testing.T) {
	a := newEditAPI(t)
	const fri, sat = "2030-01-11", "2030-01-12" // Sat starts the next plan week
	id, _ := a.plateOn(fri, a.dinner, a.chili)
	code, body := a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/copy", id),
		fmt.Sprintf(`{"cells":[{"date":%q,"slot_id":%d}],"as":"leftover"}`, sat, a.dinner))
	require.Equal(t, http.StatusCreated, code, body)
	a.plateOn(sat, a.lunch, a.curry)

	code, body = a.do(http.MethodDelete, fmt.Sprintf("/api/plates/%d", id), "")
	require.Equal(t, http.StatusOK, code, body)
	fresh, worse := issuesOf(t, body)
	requireH2(t, fresh, sat, 2)
	assert.Empty(t, worse)
}

// brokenIssues is a plan that cannot be read.
type brokenIssues struct{}

func (brokenIssues) WindowIssues(context.Context, []time.Time, time.Time) (map[time.Time][]planning.Issue, error) {
	return nil, errors.New("plan read failed")
}

func (brokenIssues) PlateDays(context.Context, []time.Time) (map[string]int, error) {
	return nil, errors.New("plan read failed")
}

// The check never stands in the way of the edit: when the plan cannot be
// read the edit is saved (a dry run still answers) and the response says the
// plan was not checked instead of looking clean.
func TestEditIssues_UnreadablePlanSavesAndSaysUnchecked(t *testing.T) {
	a := newEditAPIWith(t, brokenIssues{})
	unchecked := map[string]any{"new": []any{}, "worsened": []any{}, "checked": false}

	code, body := a.do(http.MethodPost, "/api/plates",
		fmt.Sprintf(`{"date":%q,"slot_id":%d,"components":[{"food_id":%d,"portions":1}]}`, mon, a.dinner, a.chili))
	require.Equal(t, http.StatusCreated, code, body)
	assert.Equal(t, unchecked, body["issues"])
	id := int64(body["id"].(float64))
	code, saved := a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", id), "")
	require.Equal(t, http.StatusOK, code, "the plate is saved: %v", saved)

	code, body = a.do(http.MethodPost, fmt.Sprintf("/api/plates/%d/move?dry_run=1", id),
		fmt.Sprintf(`{"date":%q,"slot_id":%d}`, tue, a.lunch))
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, unchecked, body["issues"])
	assert.Equal(t, tue, body["plates"].([]any)[0].(map[string]any)["date"], "the dry run still answers what it would do")
	_, saved = a.do(http.MethodGet, fmt.Sprintf("/api/plates/%d", id), "")
	assert.Equal(t, mon, saved["date"], "and moves nothing")
}

// scriptedIssues is a plan that is clean on each odd read (before an edit)
// and holds one H2 on each even read (after it).
type scriptedIssues struct{ reads int }

func (*scriptedIssues) PlateDays(context.Context, []time.Time) (map[string]int, error) {
	return map[string]int{}, nil
}

func (s *scriptedIssues) WindowIssues(_ context.Context, dates []time.Time, _ time.Time) (map[time.Time][]planning.Issue, error) {
	s.reads++
	if s.reads%2 == 1 {
		return map[time.Time][]planning.Issue{}, nil
	}
	return map[time.Time][]planning.Issue{dates[0]: {{
		Rule: "H2", Code: planning.CodeTooManyCookOccasions, Severity: planning.SeverityViolation, Date: mon,
		Params: map[string]any{"count": 2, "max": 1},
	}}}, nil
}

// stubTips applies every tip.
type stubTips struct{ handlers.TipService }

func (stubTips) WindowStart(context.Context, int64) (time.Time, error) {
	return time.Date(2030, 1, 5, 0, 0, 0, 0, time.UTC), nil
}

func (stubTips) Apply(context.Context, int64) (plate.Undo, error) {
	return plate.Undo{FirstEventID: 1, LastEventID: 1}, nil
}

// The plan-wide writes report like the single-meal ones: clear week, preset
// apply, copy week and tip apply carry the issues their write opened.
func TestEditIssues_PlanWideWritesCarryIssues(t *testing.T) {
	view := &scriptedIssues{}
	a := newEditAPIWith(t, view)
	check := handlers.NewEditCheck(view, time.Now)
	a.router = transport.NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), http.NotFoundHandler(), transport.Handlers{
		PlanWrite: handlers.NewPlanWriteHandler(testsvc.Plates(a.db)).WithEditCheck(check),
		Presets: handlers.NewPresetHandlerFromInterfaces(&stubPresetService{
			applyFn: func(context.Context, int64, preset.ApplyRequest) (*preset.ApplyResult, error) {
				return &preset.ApplyResult{}, nil
			},
		}).WithEditCheck(check),
		Tips: handlers.NewTipHandler(stubTips{}, nil, nil).WithEditCheck(check),
	})

	for name, call := range map[string]func() (int, map[string]any){
		"clear week": func() (int, map[string]any) {
			return a.do(http.MethodDelete, "/api/plan?from=2030-01-05&to=2030-01-11", "")
		},
		"preset apply": func() (int, map[string]any) {
			return a.do(http.MethodPost, "/api/presets/1/apply", fmt.Sprintf(`{"target_date":%q}`, mon))
		},
		"copy week": func() (int, map[string]any) {
			return a.do(http.MethodPost, "/api/presets/copy-week", `{"source_start":"2029-12-29","target_start":"2030-01-05"}`)
		},
		"tip apply": func() (int, map[string]any) {
			return a.do(http.MethodPost, "/api/tips/1/apply", "")
		},
	} {
		code, body := call()
		require.Equal(t, http.StatusOK, code, "%s: %v", name, body)
		fresh, worse := issuesOf(t, body)
		requireH2(t, fresh, mon, 2)
		assert.Empty(t, worse, name)
	}
}
