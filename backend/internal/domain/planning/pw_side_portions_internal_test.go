package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// With freezing on, a side taken off a plate that ate it from the freezer
// takes its frozen portion along: the batch freezes what its plates still eat
// frozen. One batch of rice and salad, kept a day, feeds day 0 and, frozen,
// both meals of day 2, which is above its band by one half salad.
func TestDropSidesOverBand_TakesTheFrozenPortionAlong(t *testing.T) {
	in := pwInput(pwLibrary)
	in.State.Settings.FreezingEnabled, in.State.Settings.DefaultKeepDays = true, 1
	for id, f := range in.State.Foods {
		f.Freezable = true
		in.State.Foods[id] = f
	}
	h := newPlanner(in)
	session := func(key string, id int64, portions, frozen float64) ProposedSession {
		c := pwCell(0, pwDinner)
		return ProposedSession{Key: key, FoodID: id, CookDate: c.Date, CookSlotID: c.SlotID, Portions: portions, FrozenPortions: frozen}
	}
	h.prop.Sessions = []ProposedSession{session("s1", 2, 2.25, 1.5), session("s2", pwSalad, 1.5, 1), session("s3", pwOats, 1, 1)}
	for _, c := range []plate.CellKey{pwCell(0, pwDinner), pwCell(2, pwLunch), pwCell(2, pwDinner)} {
		h.prop.Plates = append(h.prop.Plates, ProposedPlate{Date: c.Date, SlotID: c.SlotID, Components: []ProposedComponent{
			{FoodID: 2, SessionKey: "s1", Portions: 0.75}, {FoodID: pwSalad, SessionKey: "s2", Portions: 0.5},
		}})
	}
	h.prop.Plates = append(h.prop.Plates, ProposedPlate{Date: pwCell(2, 0).Date, SlotID: pwBreakfast, Components: []ProposedComponent{{FoodID: pwOats, SessionKey: "s3", Portions: 1}}})

	h.dropSidesOverBand()

	require.Len(t, h.prop.Sessions, 3)
	assert.InDelta(t, 1, h.prop.Sessions[1].Portions, 0.001, "one half salad less is made")
	assert.InDelta(t, 0.5, h.prop.Sessions[1].FrozenPortions, 0.001, "and it was a frozen one")
}

// A meal or day the user wants hearty keeps its whole main: no smaller main
// to make room for a salad.
func TestSideFor_HeartyMealKeepsItsMain(t *testing.T) {
	in := pwInput(pwLibrary)
	c := pwCell(0, pwDinner)
	_, _, mainFrac, ok := newPlanner(in).sideFor(c, in.State.Foods[2])
	require.True(t, ok)
	require.InDelta(t, mainFloorFrac, mainFrac, 0.001, "without the wish the main gives way")
	for _, w := range []LightIntent{
		{Date: "2026-12-19", Scope: LightScopeMeal, Slot: "dinner", Level: LevelHearty},
		{Date: "2026-12-19", Scope: LightScopeDay, Level: LevelHearty},
	} {
		in.State.Light = []LightIntent{w}
		_, _, _, ok := newPlanner(in).sideFor(c, in.State.Foods[2])
		assert.False(t, ok, "%s: no side that takes a quarter of the main", w.Scope)
	}
}
