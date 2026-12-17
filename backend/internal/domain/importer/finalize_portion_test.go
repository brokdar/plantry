package importer_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
)

// The review step shows the parser's per-ingredient estimate ("1 clove ≈ 3 g")
// but sends no portion_grams unless the user edits it, so Finalize must seed
// a missing portion from the same estimate, not the flat unit default.
func TestFinalize_SeedsPortionFromIngredientName(t *testing.T) {
	cases := []struct {
		name, leaf, unit string
		reviewed         *float64
		want             float64
	}{
		{"garlic clove", "Knoblauch", "clove", nil, 3},
		{"onion piece", "Zwiebel", "piece", nil, 110},
		{"egg piece", "Eier", "piece", nil, 50},
		{"a reviewed weight wins", "Zwiebel", "piece", ptr(95), 95},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newFinalizeEnv(t)
			id := e.leaf(t, tc.leaf)
			_, err := e.importer.Finalize(context.Background(), importer.FinalizeInput{
				Name: "R", Role: "main", ReferencePortions: 2,
				Children: []importer.FinalizedChild{{
					Resolution: importer.ResolutionExisting, FoodID: id,
					Amount: 2, Unit: tc.unit, PortionGrams: tc.reviewed,
				}},
			})
			require.NoError(t, err)
			ps := e.portions(t, id)
			require.Len(t, ps, 1)
			assert.Equal(t, tc.want, ps[0].Grams)
		})
	}
}

func ptr(v float64) *float64 { return &v }

// TestFinalize_VolumeWeighsWhatTheFoodDoes: a spoon of flour is not a spoon of
// water. The density is stored once, as the leaf's "ml" portion, and one the
// leaf already has is kept.
func TestFinalize_VolumeWeighsWhatTheFoodDoes(t *testing.T) {
	cases := []struct {
		name, leaf, unit string
		amount           float64
		stored           float64 // the leaf's own ml portion before, 0 for none
		grams            float64
		ml               float64 // the ml portion after, 0 for none
	}{
		{"flour by the spoon", "Mehl", "ml", 30, 0, 15.9, 0.53},
		{"oil in tbsp", "Olivenöl", "tbsp", 2, 0, 27.3, 0.91},
		{"a stored density wins", "Mehl", "ml", 30, 0.6, 18, 0.6},
		{"water", "Wasser", "ml", 250, 0, 250, 0},
		{"a food outside the table", "Fantasiesaft", "ml", 100, 0, 100, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newFinalizeEnv(t)
			id := e.leaf(t, tc.leaf)
			if tc.stored > 0 {
				require.NoError(t, e.foods.UpsertPortion(context.Background(), &food.Portion{FoodID: id, Unit: "ml", Grams: tc.stored}))
			}
			out, err := e.importer.Finalize(context.Background(), importer.FinalizeInput{
				Name: "R", Role: "main", ReferencePortions: 2,
				Children: []importer.FinalizedChild{{
					Resolution: importer.ResolutionExisting, FoodID: id, Amount: tc.amount, Unit: tc.unit,
				}},
			})
			require.NoError(t, err)
			assert.InDelta(t, tc.grams, out.Children[0].Grams, 1e-9)
			ps := e.portions(t, id)
			if tc.ml == 0 {
				assert.Empty(t, ps)
				return
			}
			require.Len(t, ps, 1)
			assert.Equal(t, food.Portion{FoodID: id, Unit: "ml", Grams: tc.ml}, ps[0])
		})
	}
}

// A count of something nobody can estimate is not seeded with a guess: the
// review must supply the weight.
func TestFinalize_UnknownCountNeedsWeight(t *testing.T) {
	e := newFinalizeEnv(t)
	id := e.leaf(t, "Fantasiefrucht")
	_, err := e.importer.Finalize(context.Background(), importer.FinalizeInput{
		Name: "R", Role: "main", ReferencePortions: 2,
		Children: []importer.FinalizedChild{{
			Resolution: importer.ResolutionExisting, FoodID: id, Amount: 2, Unit: "piece",
		}},
	})
	require.ErrorIs(t, err, domain.ErrImportInvalidResolution)
	assert.Empty(t, e.portions(t, id))
}

// The weight the review showed for a new food is the one saved, and a cup
// weight the leaf already has beats both it and the table.
func TestFinalize_VolumePrefersTheLeafThenTheReview(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cup      float64
		reviewed *float64
		grams    float64
	}{
		{"the leaf's cup", 120, ptr(9), 15},
		{"the review", 0, ptr(9), 18},
		{"the table", 0, nil, 15.9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newFinalizeEnv(t)
			id := e.leaf(t, "Mehl")
			if tc.cup > 0 {
				require.NoError(t, e.foods.UpsertPortion(context.Background(), &food.Portion{FoodID: id, Unit: "cup", Grams: tc.cup}))
			}
			shown, err := e.foods.GramsPerML(context.Background(), id)
			require.NoError(t, err)
			out, err := e.importer.Finalize(context.Background(), importer.FinalizeInput{
				Name: "R", Role: "main", ReferencePortions: 2,
				Children: []importer.FinalizedChild{{
					Resolution: importer.ResolutionExisting, FoodID: id,
					Amount: 2, Unit: "tbsp", PortionGrams: tc.reviewed,
				}},
			})
			require.NoError(t, err)
			assert.InDelta(t, tc.grams, out.Children[0].Grams, 1e-9)
			if tc.reviewed == nil || tc.cup > 0 {
				assert.InDelta(t, tc.grams, 30*shown, 1e-9, "the review shows what is saved")
			}
		})
	}
}
