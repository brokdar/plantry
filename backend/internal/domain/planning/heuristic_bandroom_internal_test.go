package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// fullDinner is a day under its band whose dinner is at the top of its slot
// band while the lunch is far below its own.
func fullDinner() (*planner, Target) {
	h, tgt := bandsPlanner(nil, bfPlates(
		[]ProposedComponent{{FoodID: bfCurry, Portions: 1, SessionKey: "a"}},
		[]ProposedComponent{{FoodID: bfBake, Portions: 1.25, SessionKey: "b"}},
	))
	h.topUpBase, h.adds = map[[2]int]float64{}, map[int]*dayAdds{} // as topUpFloors sets them
	return h, tgt
}

// PL7: a filler goes to the meal with room in its slot band.
func TestAddNoCook_MealWithRoom(t *testing.T) {
	h, _ := fillerPlanner(false, 30, false)
	b, _ := bandsPlanner(nil, nil)
	h.s.SlotBand = b.s.SlotBand
	h.in.State = h.s
	require.True(t, h.addNoCook(bfMon, false, 2200))
	assert.Len(t, plateOf(h, bfDinner).Components, 2, "the full dinner gets nothing")
	assert.Len(t, plateOf(h, bfLunch).Components, 2, "the light lunch gets the filler")
}

// PL7: a day is lifted inside the meals' bands first: the light lunch grows,
// the full dinner does not.
func TestTopUpDay_WithinBand(t *testing.T) {
	h, _ := fullDinner()
	h.withinBand = true
	h.topUpDay(bfMon, 600, true, false)
	assert.InDelta(t, 1.25, portionsOf(plateOf(h, bfDinner), bfBake), 1e-9, "the full dinner stays")
	assert.Greater(t, portionsOf(plateOf(h, bfLunch), bfCurry), 1.0, "the lunch grows")

	h, _ = fullDinner()
	h.topUpDay(bfMon, 600, true, false)
	assert.Greater(t, portionsOf(plateOf(h, bfDinner), bfBake), 1.25, "unbounded, both grow")
}

// PL7: portions that no longer fit after a late pass are fitted again, and
// the proposal handed in stays as it was.
func TestRefitBands(t *testing.T) {
	h, tgt := bandsPlanner(nil, bfPlates(
		[]ProposedComponent{{FoodID: bfCurry, Portions: 1, SessionKey: "a"}, {FoodID: bfYogurt, Grams: 200}},
		[]ProposedComponent{{FoodID: bfBake, Portions: 1, SessionKey: "b"}, {FoodID: bfCouscous, Portions: 1, SessionKey: "c"}, {FoodID: bfTofu, Grams: 200}},
	))
	before := cloneProposal(h.prop)
	out := func(p Proposal) int {
		n := 0
		for _, is := range evaluateLean(Merge(h.s, tgt, p), tgt).Issues {
			if is.Code == CodeMealOutsideSlotBand {
				n++
			}
		}
		return n
	}
	require.Equal(t, 2, out(h.prop))
	got := refitBands(ChooseInput{State: h.s, Target: tgt}, h.prop)
	assert.Zero(t, out(got))
	assert.Equal(t, before, h.prop)
}

// Protein (priority 4) ranks above a meal's place in its band: a week that
// reached its protein target is not taken back under it.
func TestFitMealsToBands_KeepsTheWeeksProteinTarget(t *testing.T) {
	fitted := func(weight float64) (before, after float64) {
		h, tgt := bandsPlanner(nil, bfPlates(
			[]ProposedComponent{{FoodID: bfCurry, Portions: 1, SessionKey: "a"}, {FoodID: bfYogurt, Grams: 200}},
			[]ProposedComponent{{FoodID: bfBake, Portions: 1, SessionKey: "b"}, {FoodID: bfCouscous, Portions: 1, SessionKey: "c"}, {FoodID: bfTofu, Grams: 200}},
		))
		perKg := 1.0 // so the target in grams is the weight
		h.s.Profile.WeightKg, h.s.Profile.ProteinGPerKg = &weight, &perKg
		h = newPlannerWith(h, tgt)
		week := func() float64 {
			ev := evaluateLean(Merge(h.s, tgt, h.prop), tgt)
			require.NotNil(t, ev.Week)
			return ev.Week.AvgProteinG
		}
		before = week()
		h.fitMealsToBands()
		return before, week()
	}
	g0, g1 := fitted(30)
	require.Less(t, g1, g0, "without a target in reach the best combination costs protein")
	b, a := fitted((g0 + g1) / 2)
	assert.GreaterOrEqual(t, a, (g0+g1)/2, "from %.1f g", b)
}

// newPlannerWith is h's proposal on a planner built from its changed state.
func newPlannerWith(h *planner, tgt Target) *planner {
	n := newPlanner(ChooseInput{State: h.s, Target: tgt})
	n.prop = h.prop
	return n
}

// PL7: among mains equal in everything that ranks higher, one too light to
// bring its meals into their band comes after one that can.
func TestPickMain_TooLightForTheBand(t *testing.T) {
	const light, full = int64(90), int64(91)
	h, _ := bandsPlanner(nil, bfPlates(nil, nil))
	base := h.s.Foods[bfCurry]
	for id, kcal := range map[int64]float64{light: 80, full: 600} {
		f := base
		f.ID, f.Name, f.Role, f.Macros.Kcal = id, "Dish", food.RoleMain, kcal
		f.Favorite = id == light // ranks the light one first otherwise
		h.s.Foods[id] = f
	}
	delete(h.s.Foods, bfCurry)
	delete(h.s.Foods, bfBake)
	c := plate.CellKey{Date: bfMon, SlotID: bfLunch}
	got, ok := h.pickMain(c)
	require.True(t, ok)
	assert.Equal(t, full, got)

	h.s.SlotBand = nil
	got, ok = h.pickMain(c)
	require.True(t, ok)
	assert.Equal(t, light, got, "without a band the favourite wins")
}
