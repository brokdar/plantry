package planning_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/availability"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
)

// A soft rule never empties the list: a main that takes the week over the
// recommended meat amount is offered with its S7 issue, after a main that does not.
func TestAlternatives_OffersAMainOverTheMeatAmountWithANote(t *testing.T) {
	s := altState()
	s.Profile.KcalTarget = f64(1500)
	// Fill every other plan cell so the week counts complete days (S7 needs
	// them), from a stew batch of its own: the chili batch keeps its two meals.
	s.Sessions = append(s.Sessions, persistedSession(9, stew, "2026-11-06", dinner, 30, false))
	next := int64(200)
	for _, c := range s.Cells {
		if c.Mode != availability.ModePlan || slices.ContainsFunc(s.Plates, func(p planning.Plate) bool { return p.Date.Equal(c.Date) && p.SlotID == c.SlotID }) {
			continue
		}
		next++
		s.Plates = append(s.Plates, persisted(next, c.Date.Format("2006-01-02"), c.SlotID, false, stew, 9))
	}
	withGroups(s, lasagne, planning.FoodGroups{MeatG: 2000})
	withGroups(s, soup, planning.FoodGroups{MeatG: 0})

	out := alts(t, s, planning.AltRequest{PlateID: altSatDinner, What: planning.AltMain})
	li, si := cookedAt(out, lasagne), cookedAt(out, soup)
	require.GreaterOrEqual(t, li, 0, "the meat-heavy main is listed")
	require.GreaterOrEqual(t, si, 0)
	assert.Less(t, si, li, "a main that keeps the meat amount comes first")
	var codes []string
	for _, is := range out[li].NewIssues {
		codes = append(codes, is.Code)
	}
	assert.Contains(t, codes, planning.CodeWeekMeatAboveDGE)
}
