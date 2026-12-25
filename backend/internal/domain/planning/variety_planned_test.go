package planning_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/window"
)

// weekState builds the state of the n-th window after the env's first one as
// the generator reads it.
func (e *svcEnv) weekState(n int) planning.State {
	e.t.Helper()
	start := e.start.AddDate(0, 0, 7*n)
	w := window.Window{Start: start, End: start.AddDate(0, 0, window.Length-1)}
	s, err := e.deps.Builder.Build(e.ctx, w, day(svcToday), w.Start, w.End)
	require.NoError(e.t, err)
	return s
}

// generateWeek plans the n-th window after the env's first one and returns
// the mains its lunches and dinners hold, by date.
func (e *svcEnv) generateWeek(n int) map[string][]int64 {
	e.t.Helper()
	req := e.req()
	req.Start = e.start.AddDate(0, 0, 7*n)
	e.ok(e.generate(req))
	plates, err := e.plates.Range(e.ctx, req.Start, req.Start.AddDate(0, 0, window.Length-1))
	require.NoError(e.t, err)
	out := map[string][]int64{}
	for _, p := range plates {
		for _, c := range p.Components {
			if p.SlotID != e.breakfast && slices.Contains(e.mains, c.FoodID) {
				out[p.DateString()] = append(out[p.DateString()], c.FoodID)
			}
		}
	}
	return out
}

func weekDishes(byDate map[string][]int64) []int64 {
	var out []int64
	for _, ids := range byDate {
		for _, id := range ids {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Next week is planned while this week is still ahead (today is before
// both): the dish of this week's first day lies before the range the state
// loads for leftovers, and the variety rule must still count it on every day
// of next week. Before, the state held only the last keep days before the
// window, so next week cooked this week's first dishes again.
func TestBuild_VarietySeesTheWeekPlannedBefore(t *testing.T) {
	e := newSvcEnv(t)
	week1 := e.generateWeek(0)
	first := week1[sat]
	require.NotEmpty(t, first, "the first day of week 1 has a main")
	dish := first[0]
	// The newest day of week 1 that eats it (a batch feeds later days too).
	last := sat
	for d, ids := range week1 {
		if slices.Contains(ids, dish) && d > last {
			last = d
		}
	}

	s := e.weekState(1)
	for _, d := range s.Window.Days() {
		c := plate.CellKey{Date: d, SlotID: e.dinner}
		got := only(check(s, targetCells(c), planning.Proposal{
			Plates: []planning.ProposedPlate{{Date: d, SlotID: e.dinner, Eaters: 1, Components: []planning.ProposedComponent{fresh(dish)}}},
		}), "H8")
		if assert.Len(t, got, 1, "%s: the dish planned for %s is a repeat", d.Format(time.DateOnly), sat) {
			assert.Equal(t, planning.CodeVarietyRepeat, got[0].Code)
			assert.Equal(t, last, got[0].Params["last_eaten"], "the newest earlier meal is named")
		}
	}

	week2 := e.generateWeek(1)
	require.NotEmpty(t, week2)
	for _, id := range weekDishes(week2) {
		assert.NotContains(t, weekDishes(week1), id, "week 2 cooks no dish of week 1: the library has other mains")
	}
}

// A library with fewer mains than the variety weeks need still gets full
// weeks: from the second week on the repeats are the variety_relaxed
// warning, never a refused plan or an empty meal.
func TestService_SmallLibraryKeepsFullWeeksWithTheWarning(t *testing.T) {
	e := newSvcEnv(t)
	for _, id := range e.mains[5:] {
		e.exec(`DELETE FROM foods WHERE id = ?`, id)
	}
	e.mains = e.mains[:5]
	for n := range 4 {
		mains := e.generateWeek(n)
		s := e.weekState(n)
		meals := 0
		for _, c := range s.Cells {
			if c.Mode == availability.ModePlan && c.SlotID != e.breakfast {
				meals++
				assert.NotEmpty(t, mains[c.Date.Format(time.DateOnly)], "week %d %s has its meals", n+1, c.Date.Format(time.DateOnly))
			}
		}
		filled := 0
		for _, ids := range mains {
			filled += len(ids)
		}
		assert.Equal(t, meals, filled, "week %d: every lunch and dinner holds a main", n+1)
		issues := planning.Check(s, planning.WindowTarget(s))
		assert.Empty(t, codes(issues, "H1"), "week %d", n+1)
		assert.NotContains(t, codes(issues, "H8"), planning.CodeVarietyRepeat, "week %d: five mains cannot fill three variety weeks, a repeat is no violation", n+1)
		if n > 0 {
			assert.Contains(t, codes(issues, "H8"), planning.CodeVarietyRelaxed, "week %d says that dishes repeat", n+1)
		}
	}
}
