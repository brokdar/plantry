package handlers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Plan redesign D1/D3: a pinned Chili batch plus an unpinned Chili session
// and an unpinned apple plate in the same range all go on the list, which no
// longer waits for an accept.
func TestShoppingList_PinnedOrNot(t *testing.T) {
	e := newShopEnv(t)
	ctx := context.Background()
	confirmed := e.chiliBatch(t)

	one, piece := 1.0, "piece"
	apple, err := e.plates.Create(ctx, plate.PlateInput{
		Date: day(t, "2026-11-04"), SlotID: e.slotID, Eaters: &one,
		Components: []plate.PlateComponent{{FoodID: e.apple.ID, Amount: &one, Unit: &piece}},
	})
	require.NoError(t, err)
	chili, err := e.plates.Create(ctx, plate.PlateInput{
		Date: day(t, "2026-11-05"), SlotID: e.slotID, Eaters: &one,
		Components: []plate.PlateComponent{{FoodID: e.chili.ID, Portions: &one}},
	})
	require.NoError(t, err)
	_, err = e.plates.Unlock(ctx, plate.RowSet{PlateIDs: []int64{apple.ID, chili.ID}})
	require.NoError(t, err)
	draft := *chili.Components[0].CookSessionID

	sessionsOf := func(b shopBody, foodID int64) []int64 {
		out := []int64{}
		for _, s := range b.Sections {
			for _, it := range s.Items {
				if it.FoodID != foodID {
					continue
				}
				for _, u := range it.UsedIn {
					if u.SessionID != nil {
						out = append(out, *u.SessionID)
					}
				}
			}
		}
		return out
	}

	code, b, raw := e.get(t, "?from=2026-11-01&to=2026-11-07")
	require.Equal(t, http.StatusOK, code, raw)
	assert.Equal(t, []int64{confirmed, draft}, sessionsOf(b, e.beans.ID))
	hasApple := false
	for _, s := range b.Sections {
		for _, it := range s.Items {
			hasApple = hasApple || it.FoodID == e.apple.ID
		}
	}
	assert.True(t, hasApple, raw)
	assert.NotContains(t, raw, "has_drafts")
}
