package planning_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// A German household reads the saved note in German (weekday words, kitchen
// words, number format); the English wording stays as it is.
func TestSavedPlanNotes_German(t *testing.T) {
	s, tgt, p := sameDishDay()
	coldFoods(&s)
	got, _ := planning.GuardDayMains(s, tgt, p, nil)
	en := strings.Join(planning.SavedPlanNotes(planning.ChooseInput{State: s, Target: tgt, Locale: "en"}, p, got), "\n")
	assert.Contains(t, en, "is a cold plate, nothing to cook: bread 50 g")
	de := strings.Join(planning.SavedPlanNotes(planning.ChooseInput{State: s, Target: tgt, Locale: "de"}, p, got), "\n")
	assert.Contains(t, de, "ist ein kalter Teller, nichts zu kochen")
	assert.NotContains(t, de, "cold plate")
	assert.NotContains(t, de, "nothing to cook")
}

func TestSavedPlanNotes_NewDishGerman(t *testing.T) {
	s := batchCooker()
	f := recipe(130, "Mild chicken curry", food.RoleMain, "omnivore", 600)
	f.ExploreTag, f.Never = true, true
	s.Foods[130] = f
	in := planning.ChooseInput{State: s, Target: windowTarget(s), ExploreQuota: 1, Locale: "de"}
	notes := planning.SavedPlanNotes(in, planning.Proposal{}, planning.Proposal{})
	require.NotEmpty(t, notes)
	assert.Contains(t, strings.Join(notes, "\n"), "Das neue Gericht Mild chicken curry passte diese Woche nicht: es enthält etwas, das du nie isst.")
}
