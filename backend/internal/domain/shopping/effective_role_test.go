package shopping_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/shopping"
)

func TestEffectiveRole(t *testing.T) {
	sec := func(s food.ShopSection) *food.ShopSection { return &s }
	role := func(r food.Role) *food.Role { return &r }
	tests := []struct {
		name       string
		f          food.Food
		want       *food.Role
		wantSource string
	}{
		{"produce", food.Food{Kind: food.KindLeaf, Name: "x", ShopSection: sec(food.SectionProduce)}, role(food.RoleSideVeg), "derived"},
		{"bakery", food.Food{Kind: food.KindLeaf, Name: "x", ShopSection: sec(food.SectionBakery)}, role(food.RoleSideStarch), "derived"},
		{"meat and fish", food.Food{Kind: food.KindLeaf, Name: "x", ShopSection: sec(food.SectionMeatFish)}, role(food.RoleSideProtein), "derived"},
		{"other", food.Food{Kind: food.KindLeaf, Name: "x", ShopSection: sec(food.SectionOther)}, nil, ""},
		{"classified by name", food.Food{Kind: food.KindLeaf, Name: "Gurke"}, role(food.RoleSideVeg), "derived"},
		{"dried chili is a seasoning", food.Food{Kind: food.KindLeaf, Name: "Getrocknete Chilischote"}, nil, ""},
		{"dried red chili", food.Food{Kind: food.KindLeaf, Name: "Dried red chili"}, nil, ""},
		{"garlic is a seasoning", food.Food{Kind: food.KindLeaf, Name: "Knoblauchzehe"}, nil, ""},
		{"fresh ginger", food.Food{Kind: food.KindLeaf, Name: "Ginger"}, nil, ""},
		{"fresh basil", food.Food{Kind: food.KindLeaf, Name: "Basilikum"}, nil, ""},
		{"Red chili peppers", food.Food{Kind: food.KindLeaf, Name: "Red chili peppers"}, nil, ""},
		{"Garlic cloves", food.Food{Kind: food.KindLeaf, Name: "Garlic cloves"}, nil, ""},
		{"Rosmarinkartoffeln", food.Food{Kind: food.KindLeaf, Name: "Rosmarinkartoffeln"}, role(food.RoleSideVeg), "derived"},
		{"Garlic mashed potatoes", food.Food{Kind: food.KindLeaf, Name: "Garlic mashed potatoes"}, role(food.RoleSideVeg), "derived"},
		{"Sun-dried tomatoes", food.Food{Kind: food.KindLeaf, Name: "Sun-dried tomatoes"}, role(food.RoleSideVeg), "derived"},
		{"Petersilienwurzel", food.Food{Kind: food.KindLeaf, Name: "Petersilienwurzel"}, role(food.RoleSideVeg), "derived"},
		{"Kräuterseitlinge", food.Food{Kind: food.KindLeaf, Name: "Kräuterseitlinge"}, role(food.RoleSideVeg), "derived"},
		{"Rote Paprikaschote", food.Food{Kind: food.KindLeaf, Name: "Rote Paprikaschote"}, role(food.RoleSideVeg), "derived"},
		{"Schnittlauch", food.Food{Kind: food.KindLeaf, Name: "Schnittlauch"}, nil, ""},
		{"Lauch", food.Food{Kind: food.KindLeaf, Name: "Lauch"}, role(food.RoleSideVeg), "derived"},
		{"Fresh parsley", food.Food{Kind: food.KindLeaf, Name: "Fresh parsley"}, nil, ""},
		{"Thyme", food.Food{Kind: food.KindLeaf, Name: "Thyme"}, nil, ""},
		{"Rosemary", food.Food{Kind: food.KindLeaf, Name: "Rosemary"}, nil, ""},
		{"Chives", food.Food{Kind: food.KindLeaf, Name: "Chives"}, nil, ""},
		{"Fresh herbs", food.Food{Kind: food.KindLeaf, Name: "Fresh herbs"}, nil, ""},
		{"Cilantro", food.Food{Kind: food.KindLeaf, Name: "Cilantro"}, nil, ""},
		{"Mint", food.Food{Kind: food.KindLeaf, Name: "Mint"}, nil, ""},
		{"Petersilie", food.Food{Kind: food.KindLeaf, Name: "Petersilie"}, nil, ""},
		{"sugar snap peas stay a side", food.Food{Kind: food.KindLeaf, Name: "Zuckerschoten"}, role(food.RoleSideVeg), "derived"},
		{"override wins", food.Food{Kind: food.KindLeaf, Name: "x", ShopSection: sec(food.SectionProduce), Role: role(food.RoleSauce)}, role(food.RoleSauce), "user"},
		{"recipe keeps its role", food.Food{Kind: food.KindComposed, Role: role(food.RoleMain)}, role(food.RoleMain), "user"},
		{"recipe without role", food.Food{Kind: food.KindComposed}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, src := shopping.EffectiveRole(&tt.f)
			assert.Equal(t, tt.wantSource, src)
			if tt.want == nil {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, *tt.want, *got)
		})
	}
}
