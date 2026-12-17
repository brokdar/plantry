package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// The oats recipe (role standalone) is the week's breakfast, not a hot main,
// and one breakfast recipe serves the days: it is cooked ahead beside the
// dinner before, and its repeat is no violation of the variety rule (a light
// slot has no other recipe to take). The window's first breakfast is the one
// exception: it is the only cooking time of that day, which its lunch and
// dinner need.
func TestHeuristic_OneBreakfastRecipeServesTheWeek(t *testing.T) {
	in := pwInput(pwLibrary, pwCell(1, pwLunch), pwCell(3, pwDinner), pwCell(5, pwLunch))
	prop, ev := pwPlan(t, in)
	breakfasts := 0
	for _, p := range prop.Plates {
		if p.SlotID != pwBreakfast {
			continue
		}
		breakfasts++
		require.NotEmpty(t, p.Components)
		if p.Date.Equal(pwStart) {
			continue
		}
		assert.Equal(t, pwOats, p.Components[0].FoodID, "breakfast on %s", p.Date.Format("Mon 02"))
	}
	assert.Equal(t, 7, breakfasts)
	assert.Empty(t, violations(Check(Merge(in.State, in.Target, prop), in.Target)))
	for _, is := range ev.Issues {
		assert.NotEqual(t, CodeVarietyRepeat, is.Code)
	}
}

// Lunch and dinner keep the variety rule: a main cooked twice with enough
// other mains is a violation; the only standalone recipe cooked twice is not.
func TestCheck_StandaloneRepeatIsRelaxedMainRepeatIsNot(t *testing.T) {
	in := pwInput(pwLibrary)
	cook := func(key string, food int64, day int, slot int64) (ProposedSession, ProposedPlate) {
		c := pwCell(day, slot)
		return ProposedSession{Key: key, FoodID: food, CookDate: c.Date, CookSlotID: c.SlotID, Portions: 1},
			ProposedPlate{Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []ProposedComponent{{FoodID: food, Portions: 1, SessionKey: key}}}
	}
	codes := func(p Proposal) map[string]string {
		in.Target.Cells = []plate.CellKey{}
		for _, pl := range p.Plates {
			in.Target.Cells = append(in.Target.Cells, plate.CellKey{Date: pl.Date, SlotID: pl.SlotID})
		}
		out := map[string]string{}
		for _, ss := range p.Sessions {
			in.Target.Cells = append(in.Target.Cells, plate.CellKey{Date: ss.CookDate, SlotID: ss.CookSlotID})
		}
		for _, is := range Check(Merge(in.State, in.Target, p), in.Target) {
			if is.Rule == "H8" {
				out[is.Code] = string(is.Severity)
			}
		}
		return out
	}
	var oats Proposal
	for i, d := range []int{0, 3} {
		s, p := cook("o"+string(rune('a'+i)), pwOats, d, pwBreakfast)
		oats.Sessions, oats.Plates = append(oats.Sessions, s), append(oats.Plates, p)
	}
	assert.Equal(t, map[string]string{CodeVarietyRelaxed: string(SeverityWarning)}, codes(oats))

	var main Proposal
	for i, d := range []int{0, 3} {
		s, p := cook("m"+string(rune('a'+i)), 3, d, pwDinner)
		main.Sessions, main.Plates = append(main.Sessions, s), append(main.Plates, p)
	}
	assert.Equal(t, map[string]string{CodeVarietyRepeat: string(SeverityViolation)}, codes(main))

	// Oats on a dinner plate are no breakfast: the hard rule holds.
	var dinnerOats Proposal
	for i, d := range []int{0, 3} {
		s, p := cook("d"+string(rune('a'+i)), pwOats, d, pwDinner)
		dinnerOats.Sessions, dinnerOats.Plates = append(dinnerOats.Sessions, s), append(dinnerOats.Plates, p)
	}
	assert.Equal(t, map[string]string{CodeVarietyRepeat: string(SeverityViolation)}, codes(dinnerOats))

	// Oats cooked beside a dinner but eaten at breakfast stay a light choice.
	var ahead Proposal
	for i, d := range []int{0, 3} {
		s, _ := cook("h"+string(rune('a'+i)), pwOats, d, pwDinner)
		_, p := cook("h"+string(rune('a'+i)), pwOats, d+1, pwBreakfast)
		ahead.Sessions, ahead.Plates = append(ahead.Sessions, s), append(ahead.Plates, p)
	}
	assert.Equal(t, map[string]string{CodeVarietyRelaxed: string(SeverityWarning)}, codes(ahead))
}
