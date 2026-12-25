package planning_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// When every main was eaten or is planned within the variety weeks, the dish
// planned longest ago comes first, so a small library goes through all its
// dishes before one repeats.
func TestHeuristic_AllRecentTakesTheDishPlannedLongestAgo(t *testing.T) {
	s := batchCooker()
	for id := range s.Foods {
		if id < 104 || (id > 107 && id < 200) {
			delete(s.Foods, id)
		}
	}
	ago := map[int64]int{104: 7, 105: 8, 106: 20, 107: 14}
	for id, days := range ago {
		s.EarlierMeals = append(s.EarlierMeals, planning.HistoryPlate{Date: s.Window.Start.AddDate(0, 0, -days), SlotID: dinner, FoodIDs: []int64{id}})
	}
	slices.SortFunc(s.EarlierMeals, func(a, b planning.HistoryPlate) int { return a.Date.Compare(b.Date) })
	p := choose(t, planning.ChooseInput{State: s, Target: windowTarget(s)})
	var order []string
	for _, ss := range p.Sessions {
		if name := fmt.Sprint(ss.FoodID); ss.FoodID < 200 && !slices.Contains(order, name) {
			order = append(order, name)
		}
	}
	require.GreaterOrEqual(t, len(order), 3)
	assert.Equal(t, []string{"106", "107", "105"}, order[:3], "planned 20, 14 and 8 days ago")
}
