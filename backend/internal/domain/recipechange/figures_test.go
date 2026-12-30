package recipechange_test

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/recipechange"
)

// stock adds the ingredients of the figures tests; two of them have no
// protein value.
func stock(t *testing.T, e *env) {
	t.Helper()
	src, zero := food.SourceManual, 0.0
	for name, v := range map[string][2]float64{
		"Tofu": {130, 14}, "Reis": {350, 7}, "Rapsöl": {880, 0}, "Brokkoli": {34, 3}, "Blumenkohl": {25, 2}, "Salz": {0, 0}, "Fond": {20, -1}, "Paprikapulver": {280, -1},
	} {
		f := &food.Food{Name: name, Kind: food.KindLeaf, Source: &src, Kcal100g: &v[0], Protein100g: &v[1], Fat100g: &zero, Carbs100g: &zero}
		if v[1] < 0 {
			f.Protein100g = nil
		}
		require.NoError(t, e.foods.Create(context.Background(), f), name)
	}
}

// page are the figures the recipe page shows for recipe id.
func (e *env) page(t *testing.T, id int64) recipechange.Figures {
	t.Helper()
	m, err := food.NewNutritionResolver(e.foods).PerPortion(context.Background(), id)
	require.NoError(t, err)
	return recipechange.Figures{Kcal: int(math.Round(m.Kcal)), ProteinG: int(math.Round(m.Protein))}
}

var stirFry = []string{"400 g Tofu", "240 g Reis", "20 g Rapsöl", "300 g Brokkoli"}

func TestChange_SaysEnergyAndProteinPerPortion(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		base, lines []string
		after       recipechange.Figures
		shown       bool
	}{
		"more tofu":                  {stirFry, with(stirFry, 0, "600 g Tofu"), recipechange.Figures{Kcal: 949, ProteinG: 55}, true},
		"less oil: only the energy":  {stirFry, with(stirFry, 2, "10 g Rapsöl"), recipechange.Figures{Kcal: 775, ProteinG: 41}, true},
		"a food new to the library":  {stirFry, append(stirFry[:4:4], "100 g Seitan"), recipechange.Figures{Kcal: 994, ProteinG: 45}, true},
		"hardly anything moves":      {stirFry, with(stirFry, 3, "310 g Brokkoli"), recipechange.Figures{Kcal: 821, ProteinG: 41}, false},
		"seasoning counts nothing":   {stirFry, append(stirFry[:4:4], "Salz"), recipechange.Figures{Kcal: 819, ProteinG: 41}, false},
		"the other way than desired": {stirFry, with(stirFry, 0, "300 g Tofu"), recipechange.Figures{Kcal: 754, ProteinG: 34}, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, "Seitan")
			stock(t, e)
			base := e.recipe(t, "Tofu-Pfanne", 2, 1, tc.base)
			before := recipechange.Figures{Kcal: 819, ProteinG: 41}
			require.Equal(t, before, e.page(t, base.ID))
			want := &recipechange.PerPortion{Before: before, After: tc.after, Shown: tc.shown}

			p := proposal("Tofu-Pfanne anders", tc.lines...)
			pv, err := e.svc.PreviewEdit(context.Background(), base.ID, p)
			require.NoError(t, err)
			assert.Equal(t, want, pv.PerPortion, "the preview")
			assert.Equal(t, before, e.page(t, base.ID), "the preview writes nothing")
			_, err = e.foods.LeafIDByName(context.Background(), "Seitan")
			assert.Error(t, err, "nor does it add a food")

			res := e.variant(t, base, p)
			require.NotZero(t, res.FoodID, res.Check.Blocks)
			assert.Equal(t, want, res.PerPortion, "the variant")
			assert.Equal(t, tc.after, e.page(t, res.FoodID), "as the page of the variant shows it")

			saved, err := e.svc.EditPreviewed(context.Background(), base.ID, p, pv)
			require.NoError(t, err)
			assert.Equal(t, want, saved.PerPortion, "the edit")
			assert.Equal(t, tc.after, e.page(t, base.ID))
		})
	}
}

// A wrong number is worse than none.
func TestChange_SaysNoFiguresWithoutNutrition(t *testing.T) {
	t.Parallel()
	withFond := slices.Concat(stirFry[:4], []string{"50 g Fond"})
	cases := map[string]struct {
		base, lines []string
		known       bool
	}{
		"in the original":     {withFond, with(withFond, 0, "600 g Tofu"), false},
		"in the change":       {stirFry, withFond, false},
		"only to taste":       {stirFry, append(stirFry[:4:4], "Paprikapulver"), true},
		"the change drops it": {withFond, stirFry, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			stock(t, e)
			base := e.recipe(t, "Tofu-Pfanne", 2, 1, tc.base)
			p := proposal("Tofu-Pfanne anders", tc.lines...)
			pv, err := e.svc.PreviewEdit(context.Background(), base.ID, p)
			require.NoError(t, err)
			res := e.variant(t, base, p)
			require.NotZero(t, res.FoodID, res.Check.Blocks)
			assert.Equal(t, tc.known, pv.PerPortion != nil)
			assert.Equal(t, tc.known, res.PerPortion != nil)
		})
	}
}

// What is not saved has no figures to tell.
func TestChange_BlockedHasNoFigures(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	stock(t, e)
	base := e.recipe(t, "Tofu-Pfanne", 2, 1, stirFry)
	assert.Nil(t, e.variant(t, base, proposal("Tofu-Pfanne", "600 g Tofu", "30 g Einhornpulver")).PerPortion)
}

func TestAsksFigures(t *testing.T) {
	t.Parallel()
	for request, want := range map[string]bool{
		"mach es eiweißreicher": true, "Mehr Eiweiss bitte": true, "with more protein": true, "fewer calories": true, "weniger Kalorien": true,
		"make it lighter": true, "etwas leichter bitte": true, "eine leichte Variante": true, "unter 500 kcal": true,
		"less energy": true, "weniger Energie": true, "a light version": true, "mach es leicht": true, "ein leichtes Abendessen daraus": true,
		"mach es leicht schärfer": false, "light soy sauce": false, "leichte Sojasauce": false, "light and fluffy": false,
		"vielleicht mit Kokosjoghurt": false, "spicier": false, "ohne Sellerie": false, "a delightful sauce": false,
	} {
		assert.Equal(t, want, recipechange.AsksFigures(request), request)
	}
}
