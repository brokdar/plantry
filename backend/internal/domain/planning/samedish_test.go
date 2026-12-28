package planning_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/airun"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper/testsvc"
)

// One dish for several lunches in a row (time_slots.same_dish_days).

// sameDish asks for the same dish for n lunches in a row; its dishes keep four
// days, the odd ones two.
func (e *svcEnv) sameDish(n int) {
	e.t.Helper()
	e.exec(`UPDATE time_slots SET same_dish_days = ? WHERE id = ?`, n, e.lunch)
	e.exec(`UPDATE foods SET keep_days = 4 WHERE role = 'main'`)
	e.exec(`UPDATE foods SET keep_days = 2 WHERE role = 'main' AND id % 2 = 1`)
}

// lunchBatches are the batches the window's lunches eat, in order, 0 for a cold
// plate.
func (e *svcEnv) lunchBatches() []int64 {
	e.t.Helper()
	var out []int64
	week := e.window()
	for d := range 7 {
		p, ok := week[key(e.start.AddDate(0, 0, d).Format(time.DateOnly), e.lunch)]
		require.True(e.t, ok, "lunch of day %d", d+1)
		id := int64(0)
		if ref := p.Components[0].CookSessionID; ref != nil {
			id = *ref
		}
		out = append(out, id)
	}
	return out
}

// noBreaks requires the board of the env's week to be without violations, but
// for the very first dinner no cooking time is left for, and without S8 hints on
// a main.
func (e *svcEnv) noBreaks(what string) {
	e.t.Helper()
	p, err := testsvc.PlanView(e.db).Plan(e.ctx, &e.start, day(svcToday))
	require.NoError(e.t, err)
	for _, is := range p.Issues {
		if is.Code != planning.CodeMissingPlate || is.Date != sat {
			assert.NotEqual(e.t, planning.SeverityViolation, is.Severity, "%s: %s %s", what, is.Code, is.Date)
		}
	}
	for _, is := range p.Soft {
		assert.False(e.t, is.Code == planning.CodeDishRepeats && is.Params["name"] != "Oats", "%s: %v", what, is.Params)
	}
}

func changes(batches []int64) int {
	n := 1
	for i := 1; i < len(batches); i++ {
		if batches[i] != batches[i-1] {
			n++
		}
	}
	return n
}

// Three weeks with dinners cooked for themselves: every week's lunches eat few
// batches, the last batch of a week goes on into the next one, and nothing is
// cooked twice. Replanning any day or any lunch of the second week changes that
// meal (the household asked for another one) and leaves the others of its run on
// their batch.
func TestService_SameDishDaysThroughEveryRun(t *testing.T) {
	e := newDayEnv(t)
	e.exec(`UPDATE app_settings SET value = '3' WHERE key = 'plan.max_dish_meals_per_week'`)
	e.noBatch(e.dinner)
	e.sameDish(4)
	first := e.start
	var before int64
	for n := range 3 {
		e.start = first.AddDate(0, 0, 7*n)
		end := finished(t, e, e.generate(e.req()))
		batches := e.lunchBatches()
		assert.LessOrEqual(t, changes(batches), 4, "week %d: %v %s", n+1, batches, end.Notes)
		if n > 0 {
			assert.Equal(t, before, batches[0], "week %d goes on with the batch of the week before", n+1)
		}
		before = batches[6]
		e.noBreaks(fmt.Sprintf("week %d", n+1))
	}

	e.start = first.AddDate(0, 0, 7)
	others := func(what string, d int, was, now []int64) {
		for i := range was {
			if i != d {
				assert.Equal(t, was[i], now[i], "%s: lunch of day %d", what, i+1)
			}
		}
	}
	for d := range 7 {
		date := e.start.AddDate(0, 0, d)
		was := e.lunchBatches()
		end := e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopeDay, Date: date}))
		require.NotEqual(t, airun.StatusError, end.Status, "%s %s", date.Weekday(), end.Notes)
		others("day "+date.Weekday().String(), d, was, e.lunchBatches())
		e.noBreaks("day " + date.Weekday().String())
	}
	for d := range 7 {
		was := e.lunchBatches()
		p := e.window()[key(e.start.AddDate(0, 0, d).Format(time.DateOnly), e.lunch)]
		end := e.runs.end(e.regenerate(planning.Scope{Kind: planning.ScopePlate, PlateID: p.ID}))
		require.NotEqual(t, airun.StatusError, end.Status, "%s", end.Notes)
		others(fmt.Sprintf("lunch %d", d+1), d, was, e.lunchBatches())
		e.noBreaks(fmt.Sprintf("lunch %d", d+1))
	}
}
