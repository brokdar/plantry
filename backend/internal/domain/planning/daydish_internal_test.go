package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// S12 dish_repeats_in_day (plan.max_dish_meals_per_day) on the pw week,
// Saturday 2026-12-19 to Friday.

// pwDay puts dishes on the first day's slots under the day's limit.
func pwDay(limit int, dishes map[int64]int64) State {
	one := 1.0
	s := pwWithSnack(pwInput(pwLibrary)).State
	s.Settings.MaxDishMealsPerDay = limit
	for _, sl := range []int64{pwBreakfast, pwLunch, pwSnack, pwDinner} {
		if id := dishes[sl]; id != 0 {
			c := pwCell(0, sl)
			s.Plates = append(s.Plates, Plate{ID: 100 + sl, Date: c.Date, SlotID: sl, Eaters: 1, Components: []Component{{FoodID: id, Portions: &one, Position: plate.PositionMain}}})
		}
	}
	return s
}

// dayRepeatSlots are the slots S12 names.
func dayRepeatSlots(s State) []int64 {
	out := []int64{}
	for _, is := range newIndex(s, WindowTarget(s)).dayDishIssues() {
		out = append(out, *is.SlotID)
	}
	return out
}

func TestDayDish_NamesEachMealBeyondTheLimit(t *testing.T) {
	thrice := map[int64]int64{pwBreakfast: 6, pwLunch: 6, pwDinner: 6}
	for _, tc := range []struct {
		name   string
		limit  int
		dishes map[int64]int64
		want   []int64
	}{
		{"one a day", 1, thrice, []int64{pwLunch, pwDinner}},
		{"two a day", 2, thrice, []int64{pwDinner}},
		{"three a day is no limit", 3, map[int64]int64{pwBreakfast: 6, pwLunch: 6, pwSnack: 6, pwDinner: 6}, []int64{}},
		{"unset is no limit", 0, thrice, []int64{}},
		{"a breakfast recipe counts too", 1, map[int64]int64{pwBreakfast: pwOats, pwSnack: pwOats, pwLunch: 6}, []int64{pwSnack}},
		{"different dishes", 1, map[int64]int64{pwLunch: 6, pwDinner: 1}, []int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, dayRepeatSlots(pwDay(tc.limit, tc.dishes)))
		})
	}
}

func TestDayDish_IssueSaysTheMealAndTheDish(t *testing.T) {
	s := pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 6})
	issues := BoardSoftIssues(s, Evaluate(s, WindowTarget(s)).Issues)
	var got []Issue
	for _, is := range issues {
		if is.Code == CodeDishDayRepeats {
			got = append(got, is)
		}
	}
	require.Len(t, got, 1, "the board shows it")
	is := got[0]
	assert.Equal(t, "S12", is.Rule)
	assert.Equal(t, SeveritySoft, is.Severity)
	assert.Equal(t, "2026-12-19", is.Date)
	assert.Equal(t, 100+pwDinner, *is.PlateID)
	assert.Equal(t, map[string]any{"food_id": int64(6), "name": "Lentil stew", "meals": 2, "max": 1}, is.Params)
}

func TestDayDish_CountsVariantsSidesRoutinesAndDays(t *testing.T) {
	both := map[int64]int64{pwLunch: 6, pwDinner: 6}

	s := pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 1})
	for _, id := range []int64{1, 6} {
		f := s.Foods[id]
		f.VariantGroup = 9
		s.Foods[id] = f
	}
	assert.Equal(t, []int64{pwDinner}, dayRepeatSlots(s), "a variant group is one dish")

	s = pwDay(1, both)
	s.Plates[0].Confirmed, s.Plates[1].Confirmed = true, true
	assert.Equal(t, []int64{pwDinner}, dayRepeatSlots(s), "pinned meals count")

	one := 1.0
	s = pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 1})
	s.Plates[1].Components = append(s.Plates[1].Components, Component{FoodID: 6, Portions: &one, Position: plate.PositionSide})
	assert.Empty(t, dayRepeatSlots(s), "a side is not the meal's dish")

	s = pwDay(1, both)
	s.Plates[1].Date = s.Plates[1].Date.AddDate(0, 0, 1)
	assert.Empty(t, dayRepeatSlots(s), "two days")

	s = pwDay(1, both)
	for i, c := range s.Cells {
		if c.Date.Equal(pwStart) && c.SlotID == pwDinner {
			s.Cells[i].Mode = availability.ModeRoutine
		}
	}
	assert.Equal(t, []int64{pwLunch}, dayRepeatSlots(s), "a routine meal counts and is never the one named")
}

// A guard compares soft issues by softKey: another dish on the same meals opens
// nothing, one more meal does.
func TestDayDish_SoftKeyIsTheMeal(t *testing.T) {
	was := softKeys(newIndex(pwDay(1, map[int64]int64{pwLunch: 6, pwDinner: 6}), Target{}).dayDishIssues())
	for _, is := range newIndex(pwDay(1, map[int64]int64{pwLunch: 1, pwDinner: 1}), Target{}).dayDishIssues() {
		assert.True(t, was[softKey(is)])
	}
	more := newIndex(pwDay(1, map[int64]int64{pwBreakfast: 6, pwLunch: 6, pwDinner: 6}), Target{}).dayDishIssues()
	require.Len(t, more, 2)
	assert.False(t, was[softKey(more[0])])
}
