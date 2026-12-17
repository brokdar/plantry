package shopping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
)

// Tap water and salted water are not bought; mineral water is.
func TestList_PlainWaterIsNotBought(t *testing.T) {
	foods := ac1Foods()
	var kids []food.FoodComponent
	names := map[int64]string{20: "Wasser", 21: "Salzwasser", 22: "Boiling water", 23: "Mineralwasser", 24: "Sparkling water", 25: "Kokoswasser"}
	for id := int64(20); id <= 25; id++ {
		foods.foods[id] = &food.Food{ID: id, Kind: food.KindLeaf, Name: names[id]}
		kids = append(kids, food.FoodComponent{ChildID: id, ChildKind: food.KindLeaf, Amount: 500, Unit: "ml", Grams: 500})
	}
	foods.children[chiliID] = append(foods.children[chiliID], kids...)
	src := &fakeSource{sessions: []plate.CookSession{chiliSession(7, 4)}}
	l, err := newSvc(src, foods).List(context.Background(), day("2026-10-31"), day("2026-11-06"), false)
	require.NoError(t, err)
	listed := map[string]bool{}
	for _, s := range l.Sections {
		for _, it := range s.Items {
			listed[it.Name] = true
		}
	}
	for _, free := range []string{"Wasser", "Salzwasser", "Boiling water"} {
		assert.False(t, listed[free], free)
	}
	for _, bought := range []string{"Mineralwasser", "Sparkling water", "Kokoswasser"} {
		assert.True(t, listed[bought], bought)
	}
	assert.Equal(t, 5, l.Count, "beans, onion and the three bought waters, but not the free ones")
}
