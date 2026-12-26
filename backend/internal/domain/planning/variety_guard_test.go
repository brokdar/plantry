package planning_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// Every main was planned within the variety weeks, so the rule is relaxed
// and the meat guard may swap in any meatless main. They are alike but for
// the day they were planned: the guard takes the one planned longest ago,
// not the one with the lowest id (planned two days before the window).
func TestGuardWeek_SwapsInTheDishPlannedLongestAgo(t *testing.T) {
	over := batchCooker()
	over.Profile.KcalTarget = f64(1800)
	for id := int64(101); id <= 110; id++ {
		if id > 107 {
			delete(over.Foods, id)
			continue
		}
		withGroups(over, id, planning.FoodGroups{MeatG: 150})
	}
	prop := choose(t, planning.ChooseInput{State: over, Target: windowTarget(over)})
	require.Greater(t, meatOf(over, prop), 300.0, "the picks overshoot")

	s := over
	planned := func(id int64, days int) {
		s.EarlierMeals = append(s.EarlierMeals, planning.HistoryPlate{Date: s.Window.Start.AddDate(0, 0, -days), SlotID: dinner, FoodIDs: []int64{id}})
	}
	for id := int64(104); id <= 107; id++ {
		planned(id, 10)
	}
	ago := map[int64]int{111: 2, 112: 3, 113: 4, 114: 19, 115: 5, 116: 6}
	for id := int64(111); id <= 116; id++ {
		s.Foods[id] = recipe(id, fmt.Sprintf("Meatless %d", id), food.RoleMain, "vegetarian", 600)
		planned(id, ago[id])
	}
	_, notes := planning.GuardWeek(s, windowTarget(s), prop, nil, "")
	require.NotEmpty(t, notes)
	assert.Contains(t, notes[0], "Meatless 114", "planned 19 days ago, the others within the last week")
}

// How long ago a dish was eaten only breaks a tie: the guard still takes the
// meatless main nearest the replaced dish in calories, eaten before or not,
// so a week with nothing planned before it is guarded as it always was.
func TestGuardWeek_FitRanksAboveHowLongAgo(t *testing.T) {
	over := batchCooker()
	over.Profile.KcalTarget = f64(1800)
	for id := int64(101); id <= 110; id++ {
		if id > 107 {
			delete(over.Foods, id)
			continue
		}
		withGroups(over, id, planning.FoodGroups{MeatG: 150})
	}
	prop := choose(t, planning.ChooseInput{State: over, Target: windowTarget(over)})
	require.Greater(t, meatOf(over, prop), 300.0, "the picks overshoot")

	s := over
	for id := int64(111); id <= 116; id++ {
		s.Foods[id] = recipe(id, fmt.Sprintf("Meatless %d", id), food.RoleMain, "vegetarian", 450)
	}
	near := recipe(114, "Meatless 114", food.RoleMain, "vegetarian", 600)
	eaten := s.Window.Start.AddDate(0, 0, -25) // before the variety weeks
	near.LastEaten = &eaten
	s.Foods[114] = near
	_, notes := planning.GuardWeek(s, windowTarget(s), prop, nil, "")
	require.NotEmpty(t, notes)
	assert.Contains(t, notes[0], "Meatless 114", "600 kcal like the dish it replaces; the others, never eaten, have 450")
}
