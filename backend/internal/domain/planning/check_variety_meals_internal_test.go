package planning

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// pwMainsRunOut is a week without batch cooking and one cooking time a day
// whose mains have run out (all but two were eaten three days ago) while seven
// breakfast recipes are uneaten: the breakfasts have no cooking time, so
// nothing cooks them.
func pwMainsRunOut() ChooseInput {
	in := pwInput(pwLibrary)
	in.State.Settings.BatchCooking = false
	for i := range 6 {
		f := in.State.Foods[pwOats]
		f.ID, f.Name = int64(21+i), fmt.Sprintf("Breakfast %d", i+1)
		in.State.Foods[f.ID] = f
	}
	eaten := pwStart.AddDate(0, 0, -3)
	for id, f := range in.State.Foods {
		if f.Role == food.RoleMain && id > 2 {
			f.LastEaten = &eaten
			in.State.Foods[id] = f
		}
	}
	return in
}

// pwLunches cooks the given mains, one a day, at lunch.
func pwLunches(mains ...int64) Proposal {
	var p Proposal
	for d, id := range mains {
		c := pwCell(d, pwLunch)
		key := fmt.Sprintf("s%d", d+1)
		p.Sessions = append(p.Sessions, ProposedSession{Key: key, FoodID: id, CookDate: c.Date, CookSlotID: c.SlotID, Portions: 1})
		p.Plates = append(p.Plates, ProposedPlate{Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: id, Portions: 1, SessionKey: key}}})
	}
	return p
}

func pwVariety(in ChooseInput, p Proposal) map[string]int {
	out := map[string]int{}
	for _, is := range Check(Merge(in.State, in.Target, p), in.Target) {
		if is.Rule == "H8" {
			out[is.Code+" "+string(is.Severity)]++
		}
	}
	return out
}

// A lunch or dinner takes a main, never a breakfast recipe. Seven lunches with
// two uneaten mains have to repeat five dishes: the rule relaxes to a warning.
// Before, the uneaten breakfast recipes counted as dishes those lunches could
// take (2 + 7 against 7 cooks), the repeats stayed violations and the run
// saved nothing.
func TestCheck_MainsRunOutRelaxesWhateverBreakfastRecipesAreLeft(t *testing.T) {
	in := pwMainsRunOut()
	got := pwVariety(in, pwLunches(1, 2, 3, 4, 5, 6, 7))
	assert.Equal(t, map[string]int{CodeVarietyRelaxed + " " + string(SeverityWarning): 5}, got)

	// With mains left the rule stays hard: main 3 again, while 1 and 2 are uneaten.
	got = pwVariety(in, pwLunches(3))
	assert.Equal(t, map[string]int{CodeVarietyRepeat + " " + string(SeverityViolation): 1}, got)
}

// The planner's own week of that household is saved: its repeats are warnings.
func TestHeuristic_MainsRunOutWeekIsNotRefused(t *testing.T) {
	in := pwMainsRunOut()
	prop, _ := pwPlan(t, in)
	require.Equal(t, map[int64]int{pwBreakfast: 7, pwDinner: 7}, pwEmpty(in, prop), "one cooking time a day: the lunches")
	for _, is := range violations(Check(Merge(in.State, in.Target, prop), in.Target)) {
		assert.NotEqual(t, "H8", is.Rule, "%s on %s", is.Code, is.Date)
	}
}
