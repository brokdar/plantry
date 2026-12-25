package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// Four mains, all planned within the variety weeks, so the rule is relaxed
// and every main is "recent". The pick still keeps a main away from its
// last meal for the days the library has mains for: the staple planned two
// days ago, which every later key prefers, is not the first dish cooked.
func TestHeuristic_RelaxedLibraryKeepsMainsApart(t *testing.T) {
	s := batchCooker()
	for id := range s.Foods {
		if id < 104 || (id > 107 && id < 200) {
			delete(s.Foods, id)
		}
	}
	staple := s.Foods[104]
	staple.Staple = true
	s.Foods[104] = staple
	for id, days := range map[int64]int{104: 2, 105: 9, 106: 20, 107: 14} {
		s.EarlierMeals = append(s.EarlierMeals, planning.HistoryPlate{Date: s.Window.Start.AddDate(0, 0, -days), SlotID: dinner, FoodIDs: []int64{id}})
	}
	p := choose(t, planning.ChooseInput{State: s, Target: windowTarget(s)})
	var order []int64
	for _, ss := range p.Sessions {
		if ss.FoodID < 200 {
			order = append(order, ss.FoodID)
		}
	}
	require.NotEmpty(t, order)
	assert.Equal(t, int64(106), order[0], "the first cook takes the main planned 20 days ago, not the staple planned 2 days ago")
	for _, ss := range p.Sessions {
		if ss.FoodID == 104 {
			assert.GreaterOrEqual(t, ss.CookDate.Sub(s.Window.Start).Hours()/24, 2.0, "the staple comes back later in the week")
		}
	}
}
