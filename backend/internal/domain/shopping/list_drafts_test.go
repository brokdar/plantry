package shopping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/shopping"
)

// Plan redesign D1/D3: the list buys for every planned row, pinned or not;
// there is no accept it waits for.
func TestList_PinnedOrNot(t *testing.T) {
	pinned := chiliSession(7, 4)
	pinned.State = plate.StateConfirmed
	unpinned := plate.CookSession{ID: 8, FoodID: sauceID, CookDate: day("2026-11-02"), CookSlotID: dinner, Portions: 2, State: plate.StateDraft}
	leaf := shopping.LeafUse{FoodID: appleID, Date: day("2026-11-02"), SlotID: 1, Eaters: 1, Amount: 1, Unit: "piece", Grams: 150}
	src := &fakeSource{sessions: []plate.CookSession{pinned, unpinned}, leaves: []shopping.LeafUse{leaf}}
	l, err := newSvc(src, ac1Foods()).List(context.Background(), day("2026-10-31"), day("2026-11-06"))
	require.NoError(t, err)
	var got []int64
	for _, s := range l.Sections {
		for _, it := range s.Items {
			got = append(got, it.FoodID)
		}
	}
	assert.ElementsMatch(t, []int64{appleID, beansID, onionID, tomatoID}, got)
}
