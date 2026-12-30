package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// S1 (ledger V73, tune-v2 g2-planner-09/-14, h2-planner-02): a replan whose
// only open hard issues are dish-variety repeats, no more than the plan had
// at the start, is saved and names each repeat; a new repeat, or any other
// hard rule (the energy floor), still saves nothing (PL1b).
func TestVarietyOnlyKept(t *testing.T) {
	t.Parallel()
	h8 := func(date string, id int64) Issue {
		d, _ := time.Parse(time.DateOnly, date)
		return issue("H8", CodeVarietyRepeat, SeverityViolation).with("food_id", id).onDate(d)
	}
	floor := issue("H9", CodeKcalBelowFloor, SeverityViolation)
	two := []Issue{h8("2026-11-30", 1), h8("2026-12-01", 2)}

	assert.True(t, varietyOnlyKept(two, 2), "as many repeats as at the start")
	assert.True(t, varietyOnlyKept(two, 3), "fewer repeats than at the start")
	assert.False(t, varietyOnlyKept(two, 1), "a repeat more than at the start")
	assert.False(t, varietyOnlyKept(append(two[:1:1], floor), 5), "an energy rule is never kept")
	assert.False(t, varietyOnlyKept(nil, 2), "nothing open: nothing to keep")

	s := State{Foods: map[int64]FoodFacts{1: {ID: 1, Name: "Chili", Kind: food.KindComposed}, 2: {ID: 2, Name: "Curry", Kind: food.KindComposed}}}
	want := []KeptRepeat{{"Chili", dateOf("2026-11-30")}, {"Curry", dateOf("2026-12-01")}}
	note := varietyKeptNote(s, two)
	assert.Contains(t, note, `Dish variety: no other dish fits`)
	assert.Contains(t, note, `"Chili" on 30 Nov 2026, "Curry" on 1 Dec 2026.`)
	assert.Equal(t, want, KeptRepeats("Light days: Mon.\n"+note+"\nBelow target: Tue"))
	s.Profile.Locale = "de"
	note = varietyKeptNote(s, two)
	assert.Contains(t, note, `Abwechslung der Gerichte: Kein anderes Gericht passt`)
	assert.Contains(t, note, `„Chili“ am 30.11.2026, „Curry“ am 1.12.2026.`)
	assert.Equal(t, want, KeptRepeats(note))
	assert.Empty(t, KeptRepeats("Light days: Mon."))
}

// The lines the save adds to a run's notes are in the household's language too.
func TestSaveNotesInGerman(t *testing.T) {
	in := pwVariants()[0].input()
	const id = 6
	name, mon := in.State.Foods[id].Name, pwCell(2, pwDinner)
	in.State.Sessions = []Session{{CookSession: plate.CookSession{ID: 7, FoodID: id}}}
	assert.Equal(t, name+" wird jetzt Montag Abendessen gekocht",
		movedNotes(in.State, []plate.AlsoChanged{{SessionID: 7, Date: mon.Date.Format(time.DateOnly), SlotID: pwDinner}}))

	_, notes := capPortions(in.State, Proposal{Plates: []ProposedPlate{{Date: mon.Date, SlotID: pwDinner, Components: []ProposedComponent{{FoodID: id, Portions: 2}}}}})
	assert.Equal(t, []string{name + ": Portionen von 2 auf 1,5 gesenkt (Mo Abendessen; höchstens 1,5 Portionen eines Gerichts pro Person)."}, notes)
}
