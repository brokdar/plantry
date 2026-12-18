package planning_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
)

// Every recipe takes longer than the Chef's weekday allowance (GATE-2), so no
// breakfast can be cooked on a weekday: the cell stays empty and the plan is
// made, it is not refused as "not enough recipes" (the library has recipes).
func TestHeuristic_AllRecipesOverAllowanceKeepsCellEmpty(t *testing.T) {
	s := baseState()
	s.Settings.BatchCooking = true
	s.Settings.ChefOn = true
	s.Profile.MinutesWeekday, s.Profile.MinutesWeekend = 30, 60
	s.SlotKind = map[int64]slot.Kind{breakfast: slot.KindLight}
	s.SlotNames = map[int64]string{breakfast: "slot.breakfast", lunch: "slot.lunch", dinner: "slot.dinner"}
	s.Profile.KcalTarget = f64(1800)
	s.Foods = map[int64]planning.FoodFacts{}
	for i := range 12 {
		id := int64(101 + i)
		f := recipe(id, fmt.Sprintf("Main %d", i+1), food.RoleMain, "omnivore", 808)
		f.ReferencePortions = 2
		f.KeepDays = intp(3)
		f.Minutes = 45
		s.Foods[id] = f
	}
	for i := range 3 {
		id := int64(301 + i)
		f := recipe(id, fmt.Sprintf("Bowl %d", i+1), food.RoleStandalone, "omnivore", 380)
		f.ReferencePortions = 2
		f.Minutes = 45
		s.Foods[id] = f
	}
	prop, err := planning.Heuristic{}.Choose(context.Background(), planning.ChooseInput{State: s, Target: windowTarget(s)})
	require.NoError(t, err)
	assert.Contains(t, prop.Notes, "No recipe for Thursday breakfast fits your 30 minutes of cooking time", "the note says why the meal stays empty")

	de, err := planning.Heuristic{}.Choose(context.Background(), planning.ChooseInput{State: s, Target: windowTarget(s), Locale: "de"})
	require.NoError(t, err)
	assert.Contains(t, de.Notes, "Kein Rezept für Donnerstag Frühstück passt in deine 30 Minuten Kochzeit", "German notes name the slot in German")
}

// A batch recipe (3+ plates) meets the weekend allowance, a one-plate recipe
// the weekday one: the note names the smaller one every time, whatever the
// order of the foods (the planner ranges over a map).
func TestHeuristic_TimeNoteNamesTheSmallestAllowance(t *testing.T) {
	s := baseState()
	s.Settings.BatchCooking = true
	s.Settings.ChefOn = true
	s.Profile.MinutesWeekday, s.Profile.MinutesWeekend = 30, 60
	s.SlotKind = map[int64]slot.Kind{breakfast: slot.KindLight}
	s.SlotNames = map[int64]string{breakfast: "slot.breakfast", lunch: "slot.lunch", dinner: "slot.dinner"}
	s.Profile.KcalTarget = f64(1800)
	s.Foods = map[int64]planning.FoodFacts{}
	for i := range 12 {
		id := int64(101 + i)
		f := recipe(id, fmt.Sprintf("Main %d", i+1), food.RoleMain, "omnivore", 808)
		f.ReferencePortions = 2
		f.KeepDays = intp(3)
		f.Minutes = 45
		s.Foods[id] = f
	}
	for i := range 3 {
		id := int64(301 + i)
		f := recipe(id, fmt.Sprintf("Bowl %d", i+1), food.RoleStandalone, "omnivore", 380)
		f.ReferencePortions = 2
		f.Minutes = 45
		s.Foods[id] = f
	}
	big := recipe(401, "Big bowl", food.RoleStandalone, "omnivore", 380)
	big.ReferencePortions = 6
	big.Minutes = 90
	s.Foods[401] = big
	for range 20 {
		prop, err := planning.Heuristic{}.Choose(context.Background(), planning.ChooseInput{State: s, Target: windowTarget(s)})
		require.NoError(t, err)
		require.Contains(t, prop.Notes, "No recipe for Thursday breakfast fits your 30 minutes of cooking time")
		require.NotContains(t, prop.Notes, "60 minutes")
	}
}
