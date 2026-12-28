//go:build spectest

package spectest

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// S12 (v1.16): a dish is on at most plan.max_dish_meals_per_day meals of a day.
// PRED: per day and dish, every meal of any slot whose main is the dish, beyond
// the first `limit` in the day's order, opens one soft dish_repeats_in_day on
// that meal, and nothing else does; at three there is none.
func TestS12_DishRepeatsInDay(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	s := e.st()
	one := 1.0

	// Saturday to Monday eat one main at one, two and three meals.
	var mains []int64
	for id, f := range s.Foods {
		if f.Role == "main" && f.Kind == "composed" && f.VariantGroup == 0 {
			mains = append(mains, id)
		}
	}
	require.NotEmpty(t, mains)
	days := s.Window.Days()
	slots := []int64{0, 0, 0}
	for id, i := range s.SlotOrder {
		if i < len(slots) {
			slots[i] = id
		}
	}
	s.Plates, s.Sessions = nil, nil
	id := int64(1000)
	for n := 1; n <= 3; n++ {
		for i := range n {
			id++
			s.Plates = append(s.Plates, planning.Plate{
				ID: id, Date: days[n-1], SlotID: slots[i], Eaters: 1,
				Components: []planning.Component{{FoodID: mains[0], Portions: &one, Position: "main"}},
			})
		}
	}

	for limit := 1; limit <= 3; limit++ {
		st := s
		st.Settings.MaxDishMealsPerDay = limit
		want, got := map[string]bool{}, map[string]bool{}
		for n := 1; n <= 3 && limit < 3; n++ {
			for i := limit; i < n; i++ {
				want[fmt.Sprintf("%s|%d", days[n-1].Format("2006-01-02"), slots[i])] = true
			}
		}
		for _, is := range planning.Evaluate(st, planning.WindowTarget(st)).Issues {
			if is.Code == planning.CodeDishDayRepeats {
				assert.Equal(t, "S12", is.Rule)
				assert.Equal(t, planning.SeveritySoft, is.Severity)
				assert.EqualValues(t, limit, is.Params["max"])
				got[fmt.Sprintf("%s|%d", is.Date, *is.SlotID)] = true
			}
		}
		assert.Equal(t, want, got, "limit %d", limit)
	}
}

// PRED: a week planned under the limit repeats dishes on fewer meals than one
// without it, cooks at no more times and leaves no more meals empty.
func TestS12_TheRunSpreadsADishAtNoCost(t *testing.T) {
	e := newEnv(t, "chat-dev", chatWeek)
	plan := func(limit int) (repeats, cooks, hard int) {
		s := e.st()
		s.Settings.MaxDishMealsPerDay = limit
		s.Plates, s.Sessions = nil, nil
		target := planning.WindowTarget(s)
		prop, err := planning.Heuristic{}.Choose(t.Context(), planning.ChooseInput{State: s, Target: target})
		require.NoError(t, err)
		s.Settings.MaxDishMealsPerDay = 1
		ev := planning.Evaluate(planning.Merge(s, target, prop), target)
		for _, is := range ev.Issues {
			if is.Code == planning.CodeDishDayRepeats {
				repeats++
			}
			if is.Severity == planning.SeverityViolation {
				hard++
			}
		}
		for _, d := range ev.Days {
			cooks += d.CookOccasions
		}
		return repeats, cooks, hard
	}
	freeRepeats, freeCooks, freeHard := plan(3)
	repeats, cooks, hard := plan(1)
	require.Positive(t, freeRepeats)
	assert.Less(t, repeats, freeRepeats)
	assert.LessOrEqual(t, cooks, freeCooks)
	assert.LessOrEqual(t, hard, freeHard)
}
