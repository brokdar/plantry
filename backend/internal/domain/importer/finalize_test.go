package importer_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/jsonld"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/importer"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

type finalizeEnv struct {
	repo     *sqlite.FoodRepo
	foods    *food.Service
	importer *importer.Service
}

func newFinalizeEnv(t *testing.T) finalizeEnv {
	t.Helper()
	db := testhelper.NewTestDB(t)
	repo := sqlite.NewFoodRepo(db)
	foods := food.NewService(repo)
	return finalizeEnv{
		repo:     repo,
		foods:    foods,
		importer: importer.NewService(nil, jsonld.Extractor{}, nil, nil, foods),
	}
}

func (e finalizeEnv) leaf(t *testing.T, name string) int64 {
	t.Helper()
	src := food.SourceManual
	f := &food.Food{
		Kind: food.KindLeaf, Name: name, Source: &src,
		Kcal100g: ptr(100.0), Protein100g: ptr(5.0), Fat100g: ptr(1.0), Carbs100g: ptr(10.0),
	}
	require.NoError(t, e.foods.Create(context.Background(), f))
	return f.ID
}

func (e finalizeEnv) portions(t *testing.T, id int64) []food.Portion {
	t.Helper()
	ps, err := e.foods.ListPortions(context.Background(), id)
	require.NoError(t, err)
	return ps
}

// importChili runs the whole import of the chefkoch fixture the way the
// wizard does: extract, link every row to a leaf by name, finalize, create.
func (e finalizeEnv) importChili(t *testing.T, leaves map[string]int64) *food.Food {
	t.Helper()
	ctx := context.Background()
	html, err := os.ReadFile("testdata/chefkoch_chili.html")
	require.NoError(t, err)
	draft, err := e.importer.Extract(ctx, importer.ExtractInput{HTML: string(html)})
	require.NoError(t, err)

	in := importer.FinalizeInput{Name: draft.Name, Role: "main", ReferencePortions: draft.ReferencePortions}
	for _, ing := range draft.Ingredients {
		id, ok := leaves[ing.Name]
		require.True(t, ok, "no leaf for %q", ing.Name)
		in.Children = append(in.Children, importer.FinalizedChild{
			Resolution: importer.ResolutionExisting, FoodID: id, Amount: ing.Amount, Unit: ing.Unit,
		})
	}
	out, err := e.importer.Finalize(ctx, in)
	require.NoError(t, err)

	f := &food.Food{Kind: food.KindComposed, Name: out.Name, ReferencePortions: &out.ReferencePortions}
	role := food.Role(out.Role)
	f.Role = &role
	for _, ch := range out.Children {
		f.Children = append(f.Children, food.FoodComponent{
			ChildID: ch.ChildID, Amount: ch.Amount, Unit: ch.Unit, Grams: ch.Grams, SortOrder: ch.SortOrder,
		})
	}
	require.NoError(t, e.foods.Create(ctx, f))
	got, err := e.foods.Get(ctx, f.ID)
	require.NoError(t, err)
	return got
}

// B5-AC3
func TestImport_CountUnitsResolveThroughPortions(t *testing.T) {
	env := newFinalizeEnv(t)
	ctx := context.Background()
	beans := env.leaf(t, "Kidneybohnen")
	onion := env.leaf(t, "Zwiebel")
	garlic := env.leaf(t, "Knoblauch")
	// Garlic already knows its clove weight; onion has no portions.
	require.NoError(t, env.foods.UpsertPortion(ctx, &food.Portion{FoodID: garlic, Unit: "clove", Grams: 4}))
	leaves := map[string]int64{"Kidneybohnen": beans, "Zwiebel": onion, "Knoblauch": garlic}

	chili := env.importChili(t, leaves)

	byChild := map[int64]food.FoodComponent{}
	for _, c := range chili.Children {
		byChild[c.ChildID] = c
	}
	assert.Equal(t, "g", byChild[beans].Unit)
	assert.InDelta(t, 400, byChild[beans].Grams, 1e-9)
	assert.Equal(t, "piece", byChild[onion].Unit)
	assert.InDelta(t, 1, byChild[onion].Amount, 1e-9)
	assert.InDelta(t, 110, byChild[onion].Grams, 1e-9, "1 piece × the estimate for an onion")
	assert.Equal(t, "clove", byChild[garlic].Unit)
	assert.InDelta(t, 2, byChild[garlic].Amount, 1e-9)
	assert.InDelta(t, 8, byChild[garlic].Grams, 1e-9, "2 cloves × the leaf's own 4 g portion")

	assert.Equal(t, []food.Portion{{FoodID: onion, Unit: "piece", Grams: 110}}, env.portions(t, onion),
		"the onion lacked a piece portion, so the import creates it")
	assert.Equal(t, []food.Portion{{FoodID: garlic, Unit: "clove", Grams: 4}}, env.portions(t, garlic),
		"the garlic portion is kept as it was")
	assert.Empty(t, env.portions(t, beans))

	// Importing the same recipe again creates no duplicate portions.
	env.importChili(t, leaves)
	assert.Len(t, env.portions(t, onion), 1)
	assert.Len(t, env.portions(t, garlic), 1)
}

func TestFinalize_CountUnitPortionGrams(t *testing.T) {
	ctx := context.Background()
	grams := func(v float64) *float64 { return &v }

	tests := []struct {
		name         string
		existing     *food.Portion
		portionGrams *float64
		unit         string
		wantGrams    float64
		wantPortions []food.Portion
		wantErr      error
	}{
		{
			name:         "edited estimate creates the portion",
			portionGrams: grams(150),
			unit:         "piece",
			wantGrams:    300,
			wantPortions: []food.Portion{{Unit: "piece", Grams: 150}},
		},
		{
			name:         "edited grams update an existing portion",
			existing:     &food.Portion{Unit: "piece", Grams: 100},
			portionGrams: grams(90),
			unit:         "piece",
			wantGrams:    180,
			wantPortions: []food.Portion{{Unit: "piece", Grams: 90}},
		},
		{
			name:         "a portion stored under an alias is matched, not duplicated",
			existing:     &food.Portion{Unit: "Stück", Grams: 110},
			unit:         "piece",
			wantGrams:    220,
			wantPortions: []food.Portion{{Unit: "Stück", Grams: 110}},
		},
		{
			name:         "edited grams update a portion stored under an alias in place",
			existing:     &food.Portion{Unit: "Stück", Grams: 110},
			portionGrams: grams(90),
			unit:         "piece",
			wantGrams:    180,
			wantPortions: []food.Portion{{Unit: "Stück", Grams: 90}},
		},
		{
			name:         "unit alias in the request is normalised",
			unit:         "Zehen",
			wantGrams:    10,
			wantPortions: []food.Portion{{Unit: "clove", Grams: 5}},
		},
		{
			name:         "non-positive portion grams are rejected",
			portionGrams: grams(0),
			unit:         "piece",
			wantErr:      domain.ErrImportInvalidResolution,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newFinalizeEnv(t)
			id := env.leaf(t, "Ei")
			if tt.existing != nil {
				p := *tt.existing
				p.FoodID = id
				require.NoError(t, env.foods.UpsertPortion(ctx, &p))
			}
			out, err := env.importer.Finalize(ctx, importer.FinalizeInput{
				Name: "Omelett", Role: "main", ReferencePortions: 1,
				Children: []importer.FinalizedChild{{
					Resolution: importer.ResolutionExisting, FoodID: id, Amount: 2,
					Unit: tt.unit, PortionGrams: tt.portionGrams,
				}},
			})
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, env.portions(t, id))
				return
			}
			require.NoError(t, err)
			require.Len(t, out.Children, 1)
			assert.InDelta(t, tt.wantGrams, out.Children[0].Grams, 1e-9)
			assert.Equal(t, food.GramsSourcePortion, out.Children[0].GramsSource)
			for i := range tt.wantPortions {
				tt.wantPortions[i].FoodID = id
			}
			assert.Equal(t, tt.wantPortions, env.portions(t, id))
		})
	}
}

func TestFinalize_MassAndVolumeUnchanged(t *testing.T) {
	env := newFinalizeEnv(t)
	ctx := context.Background()
	flour := env.leaf(t, "Mehl")
	water := env.leaf(t, "Wasser")

	out, err := env.importer.Finalize(ctx, importer.FinalizeInput{
		Name: "Teig", Role: "main", ReferencePortions: 2,
		Children: []importer.FinalizedChild{
			{Resolution: importer.ResolutionExisting, FoodID: flour, Amount: 200, Unit: "g"},
			{Resolution: importer.ResolutionExisting, FoodID: water, Amount: 250, Unit: "ml"},
		},
	})
	require.NoError(t, err)
	require.Len(t, out.Children, 2)
	assert.InDelta(t, 200, out.Children[0].Grams, 1e-9)
	assert.Equal(t, food.GramsSourceDirect, out.Children[0].GramsSource)
	assert.InDelta(t, 250, out.Children[1].Grams, 1e-9)
	assert.Equal(t, food.GramsSourceFallback, out.Children[1].GramsSource)
	assert.Empty(t, env.portions(t, flour))
	assert.Empty(t, env.portions(t, water))
}

// AC-10 (P3): a recipe with an unmatched line or a food without nutrition is
// not saved; a to-taste seasoning saves without an amount or nutrition.
func TestFinalize_P3RejectsUnmatchedAndNutritionlessLines(t *testing.T) {
	env := newFinalizeEnv(t)
	ctx := context.Background()
	rice := env.leaf(t, "Reis")
	src := food.SourceManual
	bare := &food.Food{Kind: food.KindLeaf, Name: "Mystery", Source: &src}
	require.NoError(t, env.foods.Create(ctx, bare))
	saltLeaf := &food.Food{Kind: food.KindLeaf, Name: "Salz", Source: &src}
	require.NoError(t, env.foods.Create(ctx, saltLeaf))
	role := food.RoleMain
	refs := 1.0
	dish := &food.Food{
		Kind: food.KindComposed, Name: "Dish", Role: &role, ReferencePortions: &refs,
		Children: []food.FoodComponent{{ChildID: rice, Amount: 100, Unit: "g"}},
	}
	require.NoError(t, env.foods.Create(ctx, dish))

	ok := importer.FinalizedChild{Resolution: importer.ResolutionExisting, FoodID: rice, Amount: 200, Unit: "g"}
	tests := []struct {
		name string
		row  importer.FinalizedChild
		want error
	}{
		{"skip is gone", importer.FinalizedChild{Resolution: "skip", Amount: 1, Unit: "g"}, domain.ErrImportUnmatchedLine},
		{"no food", importer.FinalizedChild{Resolution: importer.ResolutionExisting, Amount: 1, Unit: "g"}, domain.ErrImportUnmatchedLine},
		{"new leaf without nutrition", importer.FinalizedChild{Resolution: importer.ResolutionNew, FoodID: bare.ID, Amount: 1, Unit: "g"}, domain.ErrImportNoNutrition},
		{"recipe as a line", importer.FinalizedChild{Resolution: importer.ResolutionExisting, FoodID: dish.ID, Amount: 1, Unit: "g"}, domain.ErrImportNoNutrition},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := env.importer.Finalize(ctx, importer.FinalizeInput{
				Name: "R", Role: "main", ReferencePortions: 2, Children: []importer.FinalizedChild{ok, tt.row},
			})
			require.ErrorIs(t, err, tt.want)
		})
	}

	t.Run("to taste is refused on a non-seasoning", func(t *testing.T) {
		chicken := &food.Food{Kind: food.KindLeaf, Name: "Chicken breast", Source: &src}
		require.NoError(t, env.foods.Create(ctx, chicken))
		_, err := env.importer.Finalize(ctx, importer.FinalizeInput{
			Name: "R", Role: "main", ReferencePortions: 2,
			Children: []importer.FinalizedChild{ok, {Resolution: importer.ResolutionExisting, FoodID: chicken.ID, ToTaste: true}},
		})
		require.ErrorIs(t, err, domain.ErrImportInvalidResolution)
	})

	t.Run("to taste saves without an amount and counts nothing", func(t *testing.T) {
		salt := importer.FinalizedChild{Resolution: importer.ResolutionExisting, FoodID: saltLeaf.ID, ToTaste: true}
		out, err := env.importer.Finalize(ctx, importer.FinalizeInput{
			Name: "R", Role: "main", ReferencePortions: 2, Children: []importer.FinalizedChild{ok, salt},
		})
		require.NoError(t, err)
		require.Len(t, out.Children, 2)
		assert.Equal(t, importer.FinalizedFoodChild{
			ChildID: saltLeaf.ID, Amount: 1, Unit: "g", Grams: 1,
			GramsSource: food.GramsSourceDirect, SortOrder: 1, ToTaste: true,
		}, out.Children[1])

		f := &food.Food{Kind: food.KindComposed, Name: out.Name, ReferencePortions: &out.ReferencePortions, Role: &role}
		for _, ch := range out.Children {
			f.Children = append(f.Children, food.FoodComponent{ChildID: ch.ChildID, Amount: ch.Amount, Unit: ch.Unit, Grams: ch.Grams, ToTaste: ch.ToTaste})
		}
		require.NoError(t, env.foods.Create(ctx, f))
		got, err := env.foods.Get(ctx, f.ID)
		require.NoError(t, err)
		assert.True(t, got.Children[1].ToTaste, "the flag round-trips through the store")
		d, err := food.NewNutritionResolver(env.repo).PerPortionDetailed(ctx, f.ID)
		require.NoError(t, err)
		assert.True(t, d.Complete, "the bare to-taste leaf is not missing nutrition")
		assert.InDelta(t, 100, d.Macros.Kcal, 1e-9, "200 g rice at 100 kcal / 100 g over 2 portions")
	})
}
