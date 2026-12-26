package planning

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

// A leaf's stored role (a plate-position override) is not a planner role, so
// the leaf is no side candidate.
func TestBaseFacts_LeafRoleStaysOutOfCandidateLists(t *testing.T) {
	role := food.RoleSideVeg
	leaf := BaseFacts(&food.Food{ID: 1, Name: "Gurke", Kind: food.KindLeaf, Role: &role})
	assert.Empty(t, leaf.Role)
	assert.False(t, sideRole(leaf.Role))

	comp := BaseFacts(&food.Food{ID: 2, Name: "Salat", Kind: food.KindComposed, Role: &role})
	assert.Equal(t, food.RoleSideVeg, comp.Role)
	assert.True(t, sideRole(comp.Role))
}

// A recipe's times and reference portions are header facts, so the board's
// state has them like the builder's: the kitchen minutes rule reads them.
func TestBaseFacts_TimesAndReferencePortions(t *testing.T) {
	prep, cook, ref := 15, 40, 4.0
	f := BaseFacts(&food.Food{ID: 1, Kind: food.KindComposed, PrepMinutes: &prep, CookMinutes: &cook, ReferencePortions: &ref})
	assert.Equal(t, 55, f.Minutes)
	assert.Equal(t, 15, f.PrepMinutes)
	assert.True(t, f.PrepKnown)
	assert.InDelta(t, 4, f.ReferencePortions, 1e-9)

	onlyCook := BaseFacts(&food.Food{ID: 2, Kind: food.KindComposed, CookMinutes: &cook})
	assert.Equal(t, 40, onlyCook.Minutes)
	assert.False(t, onlyCook.PrepKnown, "no preparation time recorded")
	assert.InDelta(t, 1, onlyCook.ReferencePortions, 1e-9)
}
