package food_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/diet"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

func ptrDiet(c diet.Class) *diet.Class { return &c }

func dietLeaf(id int64, name string) *food.Food {
	return &food.Food{ID: id, Kind: food.KindLeaf, Name: name}
}

func dietRecipe(id int64, children ...int64) *food.Food {
	f := &food.Food{ID: id, Kind: food.KindComposed, Name: "Recipe"}
	for _, c := range children {
		f.Children = append(f.Children, food.FoodComponent{ParentID: id, ChildID: c})
	}
	return f
}

func dietNodes(foods ...*food.Food) map[int64]*food.Food {
	m := map[int64]*food.Food{}
	for _, f := range foods {
		m[f.ID] = f
	}
	return m
}

// B3-AC2 on loaded trees.
func TestSetDietClasses(t *testing.T) {
	chickpeas, feta, speck, xyz := dietLeaf(1, "Kichererbsen"), dietLeaf(2, "Feta"), dietLeaf(3, "Speck"), dietLeaf(4, "Xyz")

	t.Run("leaves classify from their name", func(t *testing.T) {
		n := dietNodes(dietLeaf(1, "Kichererbsen"), dietLeaf(2, "Feta"))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Vegan, n[1].DietClass)
		assert.Equal(t, food.DietSourceAuto, n[1].DietClassSource)
		assert.Equal(t, diet.Vegetarian, n[2].DietClass)
	})
	t.Run("a recipe is the max of its children", func(t *testing.T) {
		n := dietNodes(chickpeas, feta, dietRecipe(10, 1, 2))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Vegetarian, n[10].DietClass)
		assert.Equal(t, food.DietSourceDerived, n[10].DietClassSource)
	})
	t.Run("adding Speck makes it omnivore", func(t *testing.T) {
		n := dietNodes(chickpeas, feta, speck, dietRecipe(10, 1, 2, 3))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Omnivore, n[10].DietClass)
	})
	t.Run("an override on the recipe wins", func(t *testing.T) {
		r := dietRecipe(10, 1, 2, 3)
		r.DietOverride = ptrDiet(diet.Vegan)
		n := dietNodes(chickpeas, feta, speck, r)
		food.SetDietClasses(n)
		assert.Equal(t, diet.Vegan, n[10].DietClass)
		assert.Equal(t, food.DietSourceUser, n[10].DietClassSource)
	})
	t.Run("an unknown leaf makes the recipe unknown", func(t *testing.T) {
		n := dietNodes(chickpeas, feta, xyz, dietRecipe(10, 1, 2, 4))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Unknown, n[10].DietClass)
	})
	t.Run("but not beside meat", func(t *testing.T) {
		n := dietNodes(chickpeas, speck, xyz, dietRecipe(10, 1, 3, 4), dietRecipe(11, 10, 4))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Omnivore, n[10].DietClass)
		assert.Equal(t, diet.Omnivore, n[11].DietClass)
	})
	t.Run("a leaf override feeds the recipe", func(t *testing.T) {
		x := dietLeaf(4, "Xyz")
		x.DietOverride = ptrDiet(diet.Vegan)
		n := dietNodes(chickpeas, x, dietRecipe(10, 1, 4))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Vegan, n[10].DietClass)
		assert.Equal(t, food.DietSourceUser, n[4].DietClassSource)
	})
	t.Run("nested recipes use the sub-recipe's class", func(t *testing.T) {
		n := dietNodes(chickpeas, feta, dietRecipe(10, 1, 2), dietRecipe(11, 10, 1))
		food.SetDietClasses(n)
		assert.Equal(t, diet.Vegetarian, n[11].DietClass)
	})
	t.Run("a recipe without children, a missing child and a cycle are unknown", func(t *testing.T) {
		n := dietNodes(dietRecipe(10), dietRecipe(11, 99), dietRecipe(12, 13), dietRecipe(13, 12))
		food.SetDietClasses(n)
		for _, id := range []int64{10, 11, 12, 13} {
			assert.Equal(t, diet.Unknown, n[id].DietClass, id)
		}
	})
}

func TestService_SetDietClass(t *testing.T) {
	tests := []struct {
		name    string
		class   *diet.Class
		wantErr error
	}{
		{"set vegan", ptrDiet(diet.Vegan), nil},
		{"clear", nil, nil},
		{"unknown is not settable", ptrDiet(diet.Unknown), domain.ErrInvalidDietClass},
		{"invalid", ptrDiet("paleo"), domain.ErrInvalidDietClass},
		{"empty", ptrDiet(""), domain.ErrInvalidDietClass},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepo{}
			f, err := food.NewService(repo).SetDietClass(context.Background(), 7, tt.class)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.False(t, repo.dietClassSet, "nothing is written")
				return
			}
			require.NoError(t, err)
			assert.True(t, repo.dietClassSet)
			assert.Equal(t, tt.class, f.DietOverride)
		})
	}
}

func TestService_List_InvalidDiet(t *testing.T) {
	for _, d := range []diet.Class{diet.Unknown, "paleo"} {
		_, err := food.NewService(&fakeRepo{}).List(context.Background(), food.ListQuery{Diet: d})
		require.ErrorIs(t, err, domain.ErrInvalidDietClass, d)
	}
}

// A leaf is classified by all its names: the German name may say nothing
// ("Zorbel") while the English or the database's name does; the strictest
// known class wins, a stored override beats them, and a recipe follows.
func TestSetDietClasses_ReadsEveryName(t *testing.T) {
	named := func(id int64, name string, names food.Names) *food.Food {
		f := dietLeaf(id, name)
		f.Names = names
		return f
	}
	bacon := named(1, "Zorbelbrust", food.Names{food.LangDE: "Zorbelbrust", food.LangSource: "Pork, cured, bacon, unprepared"})
	cheese := named(2, "Quarbel", food.Names{food.LangDE: "Quarbel", food.LangEN: "Cheese, swiss"})
	nameless := named(3, "Xyzzy", food.Names{food.LangEN: "Xyzzy"})
	mixed := named(4, "Linsen", food.Names{food.LangDE: "Linsen", food.LangEN: "Lentils with bacon"})
	overridden := named(5, "Zorbelbrust", food.Names{food.LangSource: "Pork, cured, bacon"})
	overridden.DietOverride = ptrDiet(diet.Vegan)
	recipe := dietRecipe(6, 1, 2)
	veg := dietRecipe(7, 5, 2)
	nodes := dietNodes(bacon, cheese, nameless, mixed, overridden, recipe, veg)
	food.SetDietClasses(nodes)
	assert.Equal(t, diet.Omnivore, bacon.DietClass)
	assert.Equal(t, diet.Vegetarian, cheese.DietClass)
	assert.Equal(t, diet.Unknown, nameless.DietClass)
	assert.Equal(t, diet.Omnivore, mixed.DietClass, "any omnivore name makes it omnivore")
	assert.Equal(t, diet.Vegan, overridden.DietClass)
	assert.Equal(t, food.DietSourceUser, overridden.DietClassSource)
	assert.Equal(t, diet.Omnivore, recipe.DietClass)
	assert.Equal(t, diet.Vegetarian, veg.DietClass, "a recipe follows its children, an override included")
}
