package planning_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// Every dish of the library was planned within the variety weeks, so the
// rule is relaxed. A heuristic generation still keeps a main away from its
// last meal for the days the library has a main for (here 14: the stew was
// planned 15 days ago): nearer, the repeat stays a violation for the run's
// repairs, and the saved plan holds the warning either way.
func TestCheck_RelaxedVarietyKeepsMainsApartWhileGenerating(t *testing.T) {
	s := baseState()
	for id, days := range map[int64]int{chili: 2, oats: 3, curry: 10, soup: 12, stew: 15} {
		s.EarlierMeals = append(s.EarlierMeals, planning.HistoryPlate{Date: s.Window.Start.AddDate(0, 0, -days), SlotID: dinner, FoodIDs: []int64{id}})
	}
	c := cell(sat, dinner)
	h8 := func(s planning.State, id int64) planning.Issue {
		got := only(check(s, targetCells(c), planning.Proposal{
			Plates: []planning.ProposedPlate{{Date: c.Date, SlotID: c.SlotID, Eaters: 1, Components: []planning.ProposedComponent{fresh(id)}}},
		}), "H8")
		require.Len(t, got, 1)
		return got[0]
	}

	for _, id := range []int64{chili, curry} {
		is := h8(planning.KeepApart(s), id)
		assert.Equal(t, planning.CodeVarietyRepeat, is.Code, "food %d was planned within the 14 days", id)
		assert.Equal(t, planning.SeverityViolation, is.Severity)
		assert.Equal(t, 14, is.Params["kept_days"])

		saved := planning.SavedIssues([]planning.Issue{is})[0]
		assert.Equal(t, planning.CodeVarietyRelaxed, saved.Code, "the saved plan holds the warning")
		assert.Equal(t, planning.SeverityWarning, saved.Severity)
		assert.NotContains(t, saved.Params, "kept_days")
		assert.Contains(t, is.Params, "kept_days", "the run's own issue is left as it was")

		assert.Equal(t, planning.CodeVarietyRelaxed, h8(s, id).Code, "outside a heuristic generation the repeat is the warning")
	}
	assert.Equal(t, planning.CodeVarietyRelaxed, h8(planning.KeepApart(s), stew).Code, "the stew is the dish planned longest ago")
}
