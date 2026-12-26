package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/planning"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

func TestPlanAcceptRepo_PutListDelete(t *testing.T) {
	ctx := context.Background()
	repo := sqlite.NewPlanAcceptRepo(testhelper.NewTestDB(t))
	d := func(s string) time.Time { x, _ := time.Parse(time.DateOnly, s); return x }
	week, next := d("2030-01-05"), d("2030-01-12")
	one, two := 1.0, 2.0

	got, err := repo.List(ctx, week)
	require.NoError(t, err)
	assert.Empty(t, got)

	require.NoError(t, repo.Put(ctx, week, planning.Acceptance{Key: "H2|too_many_cook_occasions|2030-01-07|0", Level: &one}))
	require.NoError(t, repo.Put(ctx, week, planning.Acceptance{Key: "H8|variety_repeat|2030-01-07|3|12"}))
	require.NoError(t, repo.Put(ctx, next, planning.Acceptance{Key: "H2|too_many_cook_occasions|2030-01-13|0", Level: &one}))

	got, err = repo.List(ctx, week)
	require.NoError(t, err)
	assert.Equal(t, planning.Accepted{
		"H2|too_many_cook_occasions|2030-01-07|0": {Key: "H2|too_many_cook_occasions|2030-01-07|0", Level: &one},
		"H8|variety_repeat|2030-01-07|3|12":       {Key: "H8|variety_repeat|2030-01-07|3|12"},
	}, got, "one window's rows; a rule without a measure has no level")

	// Accepting again replaces the level.
	require.NoError(t, repo.Put(ctx, week, planning.Acceptance{Key: "H2|too_many_cook_occasions|2030-01-07|0", Level: &two}))
	got, err = repo.List(ctx, week)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.InDelta(t, 2, *got["H2|too_many_cook_occasions|2030-01-07|0"].Level, 1e-9)

	require.NoError(t, repo.Delete(ctx, week, "H8|variety_repeat|2030-01-07|3|12"))
	require.NoError(t, repo.Delete(ctx, week, "H8|variety_repeat|2030-01-07|3|12"), "deleting nothing is no error")
	got, err = repo.List(ctx, week)
	require.NoError(t, err)
	assert.Len(t, got, 1)

	require.NoError(t, repo.DeleteBefore(ctx, next))
	got, err = repo.List(ctx, week)
	require.NoError(t, err)
	assert.Empty(t, got, "the earlier window is pruned")
	got, err = repo.List(ctx, next)
	require.NoError(t, err)
	assert.Len(t, got, 1, "the window starting that day stays")
}
