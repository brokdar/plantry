package shopping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/plate"
	"github.com/jaltszeimer/plantry/backend/internal/domain/units"
)

// A spice a recipe gave in spoons is bought by weight, a sauce or oil a
// recipe gave in grams by volume; the grams bought stay the same.
func TestList_SpicesInGramsSaucesInMl(t *testing.T) {
	foods := ac1Foods()
	foods.foods[30] = &food.Food{ID: 30, Kind: food.KindLeaf, Name: "Safran"}
	foods.foods[31] = &food.Food{ID: 31, Kind: food.KindLeaf, Name: "Sojasoße"}
	foods.foods[32] = &food.Food{ID: 32, Kind: food.KindLeaf, Name: "Olivenöl"}
	foods.foods[33] = &food.Food{ID: 33, Kind: food.KindLeaf, Name: "Hühnerbrühe"}
	foods.foods[34] = &food.Food{ID: 34, Kind: food.KindLeaf, Name: "Gemüsebrühepulver"}
	foods.foods[35] = &food.Food{ID: 35, Kind: food.KindLeaf, Name: "Chicken stock cube"}
	foods.children[chiliID] = append(foods.children[chiliID],
		food.FoodComponent{ChildID: 30, ChildKind: food.KindLeaf, Amount: 15, Unit: "ml", Grams: 3},    // 1 EL Safranfäden
		food.FoodComponent{ChildID: 31, ChildKind: food.KindLeaf, Amount: 64, Unit: "g", Grams: 64},    // 4 EL Sojasoße
		food.FoodComponent{ChildID: 32, ChildKind: food.KindLeaf, Amount: 20, Unit: "ml", Grams: 18},   // stays ml
		food.FoodComponent{ChildID: 33, ChildKind: food.KindLeaf, Amount: 500, Unit: "ml", Grams: 500}, // stays ml
		food.FoodComponent{ChildID: 34, ChildKind: food.KindLeaf, Amount: 20, Unit: "g", Grams: 20},    // a powder stays g
		food.FoodComponent{ChildID: 35, ChildKind: food.KindLeaf, Amount: 10, Unit: "ml", Grams: 4},    // a cube by the spoon: g
	)
	src := &fakeSource{sessions: []plate.CookSession{chiliSession(7, 4)}}
	l, err := newSvc(src, foods).List(context.Background(), day("2026-10-31"), day("2026-11-06"), false)
	require.NoError(t, err)

	sec, saffron := findItem(t, l, 30)
	assert.Equal(t, food.SectionSpicesOils, sec)
	assert.Equal(t, units.Quantity{Amount: 3, Unit: "g"}, saffron.Display)
	assert.InDelta(t, 3, saffron.TotalGrams, 1e-9)

	_, soy := findItem(t, l, 31)
	assert.Equal(t, units.Quantity{Amount: 64, Unit: "ml"}, soy.Display)
	assert.InDelta(t, 64, soy.TotalGrams, 1e-9)

	_, oil := findItem(t, l, 32)
	assert.Equal(t, units.Quantity{Amount: 20, Unit: "ml"}, oil.Display)
	_, broth := findItem(t, l, 33)
	assert.Equal(t, units.Quantity{Amount: 500, Unit: "ml"}, broth.Display)

	sec, powder := findItem(t, l, 34)
	assert.Equal(t, food.SectionSpicesOils, sec)
	assert.Equal(t, units.Quantity{Amount: 20, Unit: "g"}, powder.Display)
	sec, cube := findItem(t, l, 35)
	assert.Equal(t, food.SectionSpicesOils, sec)
	assert.Equal(t, units.Quantity{Amount: 4, Unit: "g"}, cube.Display)
}
