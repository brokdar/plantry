package sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// The user's word on an ingredient's allergens comes with every way a leaf is
// read, and no write but SetAllergens and deleting the food changes it: losing
// "holds nuts" silently is the worst that can happen here.
func TestFoodRepo_AllergenWordsSurviveEveryWrite(t *testing.T) {
	ctx := context.Background()
	conn := testhelper.NewTestDB(t)
	repo := sqlite.NewFoodRepo(conn)
	yes, no := true, false
	f := namedLeaf(t, repo, "Ketchup", nil)
	other := namedLeaf(t, repo, "Senf", nil)
	want := map[string]bool{"celery": true, "nuts": false}

	got, err := repo.SetAllergens(ctx, f.ID, map[string]*bool{"celery": &yes, "nuts": &no})
	require.NoError(t, err)
	assert.Equal(t, want, got.AllergenWords)

	stays := func(when string) {
		t.Helper()
		got, err := repo.Get(ctx, f.ID)
		require.NoError(t, err)
		assert.Equal(t, want, got.AllergenWords, when)
	}
	stays("read back")

	// An editor that never loaded the words sends the food without them.
	require.NoError(t, repo.Update(ctx, &food.Food{ID: f.ID, Name: "Tomatenketchup", Kind: food.KindLeaf, Source: f.Source}))
	stays("after an edit")

	list, err := repo.List(ctx, food.ListQuery{Kind: food.KindLeaf, Limit: 10})
	require.NoError(t, err)
	require.Len(t, list.Items, 2)
	for _, it := range list.Items {
		if it.ID == f.ID {
			assert.Equal(t, want, it.AllergenWords, "in the list")
		} else {
			assert.Empty(t, it.AllergenWords)
		}
	}
	byIDs, err := repo.LookupByIDs(ctx, []int64{f.ID, other.ID})
	require.NoError(t, err)
	assert.Equal(t, want, byIDs[f.ID].AllergenWords)
	assert.Empty(t, byIDs[other.ID].AllergenWords)

	// A copy made through Create carries them.
	cp, err := repo.Get(ctx, f.ID)
	require.NoError(t, err)
	cp.ID, cp.Name, cp.Names = 0, "Ketchup scharf", nil
	require.NoError(t, repo.Create(ctx, cp))
	stored, err := repo.Get(ctx, cp.ID)
	require.NoError(t, err)
	assert.Equal(t, want, stored.AllergenWords, "in a copy")

	// Clearing one group leaves the other, and a word can be changed.
	got, err = repo.SetAllergens(ctx, f.ID, map[string]*bool{"celery": nil, "nuts": &yes})
	require.NoError(t, err)
	assert.Equal(t, map[string]bool{"nuts": true}, got.AllergenWords)

	_, err = repo.SetAllergens(ctx, 9999, map[string]*bool{"celery": &yes})
	require.ErrorIs(t, err, domain.ErrNotFound)

	require.NoError(t, repo.Delete(ctx, f.ID))
	var n int
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM food_allergens WHERE food_id = ?`, f.ID).Scan(&n))
	assert.Zero(t, n, "deleted with the food")
}
