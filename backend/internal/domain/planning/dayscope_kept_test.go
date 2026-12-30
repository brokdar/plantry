package planning_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// newKeptCookEnv is the household of the e2e generate spec: default plan
// settings (one cooking time a day), a light breakfast, lunch and dinner, a
// 2200 kcal target and ten mains that keep three days; cold adds a bread, a
// cheese and a cucumber. Its generated week cooks a batch on Tuesday lunch that
// Wednesday eats while Wednesday dinner cooks its own, so a Tuesday replan
// keeps that cook on Tuesday (keepCooks) and Tuesday may not cook again. The
// plate service's clock reads *today.
func newKeptCookEnv(t *testing.T, cold bool, today *string) *svcEnv {
	t.Helper()
	parallel(t)
	db := testhelper.NewTestDB(t)
	e := &svcEnv{t: t, ctx: context.Background(), db: db, start: day(sat)}
	e.breakfast = e.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active, kind) VALUES ('slot.breakfast', 'coffee', 0, 1, 'light')`)
	e.lunch = e.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.lunch', 'sun', 1, 1)`)
	e.dinner = e.insert(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 2, 1)`)
	require.NoError(t, testsvc.Settings(db).Set(e.ctx, "plan.shopping_day", "5"))
	e.exec(`UPDATE user_profile SET household_portions = 1, diet_type = 'omnivore', kcal_target = 2200, protein_pct = 30, fat_pct = 30, carbs_pct = 40 WHERE id = 1`)
	beans := e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES ('Bohnen', 'leaf', 'manual', 490, 8, 2, 18)`)
	for i := range 10 {
		id := e.insert(`INSERT INTO foods (name, kind, role, reference_portions, keep_days) VALUES (?, 'composed', 'main', 4, 3)`, fmt.Sprintf("Main %02d", i+1))
		e.exec(`INSERT INTO food_components (parent_id, child_id, amount, unit, grams) VALUES (?, ?, 600, 'g', 600)`, id, beans)
		e.mains = append(e.mains, id)
	}
	if cold {
		for _, f := range []struct {
			name       string
			kcal, prot float64
		}{{"Vollkornbrot", 230, 8}, {"Gouda Käse", 350, 25}, {"Gurke", 12, 0.6}} {
			e.insert(`INSERT INTO foods (name, kind, source, kcal_100g, protein_100g, fat_100g, carbs_100g) VALUES (?, 'leaf', 'manual', ?, ?, 2, 20)`, f.name, f.kcal, f.prot)
		}
	}
	e.deps = testsvc.PlanningDeps(db)
	e.plates, e.avail = testsvc.PlanAt(db, nil, func() time.Time { return day(*today) })
	e.deps.Plates, e.deps.Cells, e.deps.Overrides = e.plates, e.avail, e.avail
	e.runs = newFakeRuns(t, db)
	e.deps.RunLog, e.deps.Runs = e.runs, e.runs
	e.deps.Go = func(f func()) { f() }
	e.svc = planning.NewService(e.deps)
	return e
}

// A day replan keeps the cook its later meals eat on the day (keepCooks), and
// that cook uses the day's one cooking time. The breakfast before it ate an
// earlier day's batch, which shrank to its other meals when the day's plates
// went: no spare portion, nothing may be cooked, and the run saved the day
// with breakfast empty (partial, a missing plate) without a word. Now the meal
// is fed: a cold plate where the library has one, else the earlier batch grows
// again, unless it is at its recipe's reference portions or was cooked before
// today; then the meal stays empty and the note names it.
func TestDayReplan_MealBeforeAKeptCookIsFed(t *testing.T) {
	testhelper.Slow(t, "plans four weeks and replans a day of each; one goroutine, nothing for -race to find")
	for _, c := range []struct {
		name  string
		cold  bool
		ref   int    // the mains' reference portions at the replan (the week is generated with 4)
		today string // the day of the replan
		fed   bool
	}{
		{"a cold plate", true, 4, svcToday, true},
		{"an earlier batch grows", false, 8, svcToday, true},
		{"not past its reference portions", false, 4, svcToday, false},
		{"not a batch cooked before today", false, 8, tue, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			today := svcToday
			e := newKeptCookEnv(t, c.cold, &today)
			e.ok(e.generate(e.req()))
			before := e.window()
			require.Len(t, before, 21, "the generated week is full")
			ate := before[key(tue, e.breakfast)].Components[0].CookSessionID
			require.NotNil(t, ate)
			earlier, err := e.plates.Session(e.ctx, *ate)
			require.NoError(t, err)
			require.True(t, earlier.CookDate.Before(day(tue)), "Tuesday breakfast ate an earlier day's batch")

			// The recipe as a larger pot: a portion stays 150 g.
			e.exec(`UPDATE foods SET reference_portions = ? WHERE kind = 'composed'`, c.ref)
			e.exec(`UPDATE food_components SET amount = ?, grams = ?`, 150*c.ref, 150*c.ref)
			today = c.today
			req := e.req()
			req.Today, req.Scope = day(c.today), planning.Scope{Kind: planning.ScopeDay, Date: day(tue)}
			id, err := e.svc.Regenerate(e.ctx, req)
			require.NoError(t, err)
			end := e.runs.end(id)
			after := e.window()
			if !c.fed {
				// Lunch and dinner are planned; the breakfast nothing may feed is named.
				require.Equal(t, airun.StatusPartial, end.Status, "%s %s %s", end.ErrorKey, end.ViolationsJSON, end.Notes)
				assert.NotContains(t, after, key(tue, e.breakfast))
				assert.Contains(t, after, key(tue, e.lunch))
				assert.Contains(t, after, key(tue, e.dinner))
				assert.Contains(t, end.Notes, "Tue breakfast stays empty: no cooking time is left that day")
				still, err := e.plates.Session(e.ctx, earlier.ID)
				require.NoError(t, err)
				assert.Less(t, still.Portions, earlier.Portions, "the earlier batch lost the meal and did not grow back")
				return
			}
			require.Equal(t, airun.StatusOK, end.Status, "%s %s %s", end.ErrorKey, end.ViolationsJSON, end.Notes)
			for _, slot := range []int64{e.breakfast, e.lunch, e.dinner} {
				assert.Contains(t, after, key(tue, slot), "no meal of the day is left empty")
			}

			// The day still cooks once, at the cell of the cook it kept.
			cells := map[int64]bool{}
			kept := false
			for _, p := range after {
				for _, pc := range p.Components {
					if pc.CookSessionID == nil {
						continue
					}
					v, err := e.plates.Session(e.ctx, *pc.CookSessionID)
					require.NoError(t, err)
					assert.Empty(t, v.Warnings, "%s", v.FoodName)
					if v.CookDate.Equal(day(tue)) {
						cells[v.CookSlotID] = true
						kept = kept || p.Date.After(day(tue))
					}
				}
			}
			assert.Len(t, cells, 1, "one cooking time")
			assert.True(t, kept, "the cook Wednesday eats stayed on Tuesday")

			bf := after[key(tue, e.breakfast)]
			if c.cold {
				assert.Contains(t, end.Notes, "Tue breakfast is a cold plate")
				return
			}
			// The earlier batch cooks one portion more and covers its meals.
			require.NotNil(t, bf.Components[0].CookSessionID)
			grown, err := e.plates.Session(e.ctx, *bf.Components[0].CookSessionID)
			require.NoError(t, err)
			assert.True(t, grown.CookDate.Before(day(tue)), "cooked on %s", grown.CookDate.Format(time.DateOnly))
			assert.Empty(t, grown.Warnings)
			assert.InDelta(t, grown.Consumed, grown.Portions, plate.PortionEpsilon)
			assert.LessOrEqual(t, grown.Portions, float64(c.ref))
			assert.Equal(t, "leftovers", planning.ReasonCode(bf.Reason))
		})
	}
}

// A meal no fallback fills is named in the saved note: the cell is not left
// without a word.
func TestSavedPlanNotes_NameAMealLeftEmptyByTheCookingCap(t *testing.T) {
	t.Parallel()
	s, tgt, p := emptyLunchDay()
	notes := strings.Join(planning.SavedPlanNotes(planning.ChooseInput{State: s, Target: tgt}, p, p), "\n")
	assert.Contains(t, notes, "stays empty: no cooking time is left that day")
	filled, _ := planning.FillEmptyMeals(planning.ChooseInput{State: s, Target: tgt}, p, nil)
	notes = strings.Join(planning.SavedPlanNotes(planning.ChooseInput{State: s, Target: tgt}, p, filled), "\n")
	assert.NotContains(t, notes, "stays empty")
}
