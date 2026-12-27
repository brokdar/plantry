package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// kitchenPlanner is sideAddPlanner's Monday with 30 kitchen minutes: the oats
// take 5 of them, the curry and the bake 10 each (25 in all), a side dish 10.
func kitchenPlanner() *planner {
	h := sideAddPlanner()
	h.s.Profile.MinutesWeekday, h.s.Profile.MinutesWeekend = 30, 60
	for id, prep := range map[int64]int{bfOats: 5, bfCurry: 10, bfBake: 10, bfCouscous: 10, sdRice: 10} {
		kitchenPrep(h, id, prep)
	}
	return h
}

func kitchenPrep(h *planner, id int64, prep int) {
	f := h.s.Foods[id]
	f.PrepMinutes, f.PrepKnown, f.Minutes = prep, true, prep+20
	h.s.Foods[id] = f
	h.in.State = h.s
}

// addSide adds no side whose cooking takes the day over its kitchen minutes,
// but a side eaten from a batch in the fridge costs no minutes: it comes.
func TestAddSide_KitchenMinutesCountOnlyWhatIsCooked(t *testing.T) {
	h := kitchenPlanner()
	h.addSide(bfMon, 2200)
	assert.Zero(t, sideOnLunch(h), "25 + 10 minutes are over 30")

	h = kitchenPlanner()
	h.s.Sessions = []Session{{CookSession: plate.CookSession{
		ID: 50, FoodID: bfCouscous, CookDate: bfMon.AddDate(0, 0, -1), CookSlotID: bfDinner, Portions: 2,
	}}}
	h.in.State = h.s
	h.addSide(bfMon, 2200)
	assert.Equal(t, bfCouscous, sideOnLunch(h), "yesterday's couscous is not cooked again")

	h = kitchenPlanner()
	kitchenPrep(h, sdRice, 5)
	h.addSide(bfMon, 2200)
	assert.Equal(t, sdRice, sideOnLunch(h), "25 + 5 minutes fit")
}

// kitchenUse reads the plan as it is: a cook that moved to another day is no
// longer counted on the first (a day more and three slots less once gave the
// same cache key).
func TestKitchenUse_SeesAMovedCook(t *testing.T) {
	h := kitchenPlanner()
	got, _ := h.kitchenUse(bfMon)
	require.Equal(t, 25, got)
	h.prop.Sessions[2].CookDate, h.prop.Sessions[2].CookSlotID = bfMon.AddDate(0, 0, 1), bfDinner-3
	got, _ = h.kitchenUse(bfMon)
	assert.Equal(t, 15, got, "the bake is cooked on Tuesday now")
}

// Beside a fresh main no side comes that takes the day over its kitchen
// minutes; in a side swap such a side comes after every other.
func TestSideFor_NoSideOverTheDaysKitchenMinutes(t *testing.T) {
	lunch := plate.CellKey{Date: bfMon, SlotID: bfLunch}
	fresh := func(curryPrep int) *planner {
		h := kitchenPlanner()
		h.prop = Proposal{}
		kitchenPrep(h, bfCurry, curryPrep)
		return h
	}
	h := fresh(25)
	_, _, _, ok := h.sideFor(lunch, h.s.Foods[bfCurry])
	assert.False(t, ok, "25 + 10 minutes are over 30")
	h = fresh(20)
	_, _, _, ok = h.sideFor(lunch, h.s.Foods[bfCurry])
	assert.True(t, ok, "20 + 10 fit")

	h = fresh(10)
	kitchenPrep(h, bfCouscous, 40)
	got, ok := h.pickSide(lunch, bfCurry, nil, 0, "")
	require.True(t, ok)
	assert.Equal(t, sdRice, got, "the couscous alone is over the day: last")
	kitchenPrep(h, sdRice, 40)
	_, ok = h.pickSide(lunch, bfCurry, nil, 0, "")
	assert.True(t, ok, "a swap still gets a side when none fits")
}

// A light meal cooked ahead takes the latest cooking time before it whose day
// stays within its kitchen minutes, else the latest.
func TestAheadAt_TakesACookingTimeWithRoom(t *testing.T) {
	tue := bfMon.AddDate(0, 0, 1)
	build := func(monPrep, tuePrep int) *planner {
		h := kitchenPlanner()
		h.s.Window.End = tue
		kitchenPrep(h, bfBake, monPrep)
		kitchenPrep(h, bfCurry, tuePrep)
		h.prop = Proposal{
			Sessions: []ProposedSession{
				{Key: "b", FoodID: bfBake, CookDate: bfMon, CookSlotID: bfDinner, Portions: 1},
				{Key: "a", FoodID: bfCurry, CookDate: tue, CookSlotID: bfDinner, Portions: 1},
			},
			Plates: []ProposedPlate{
				{Date: bfMon, SlotID: bfDinner, Eaters: 1, Components: []ProposedComponent{{FoodID: bfBake, Portions: 1, SessionKey: "b"}}},
				{Date: tue, SlotID: bfDinner, Eaters: 1, Components: []ProposedComponent{{FoodID: bfCurry, Portions: 1, SessionKey: "a"}}},
			},
		}
		return h
	}
	wed := plate.CellKey{Date: bfMon.AddDate(0, 0, 2), SlotID: bfBreakfast}
	at := func(h *planner) (string, bool) {
		ps, fits := h.aheadAt(h.s.Foods[bfOats], wed) // the oats take 5 minutes
		require.NotNil(t, ps)
		return ps.Key, fits
	}

	key, fits := at(build(10, 10))
	assert.Equal(t, "a", key, "both days have room: the evening before")
	assert.True(t, fits)
	key, fits = at(build(10, 30))
	assert.Equal(t, "b", key, "Tuesday is full: Monday's cooking time")
	assert.True(t, fits)
	key, fits = at(build(30, 30))
	assert.Equal(t, "a", key, "no day has room: the latest")
	assert.False(t, fits)
}
