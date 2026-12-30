package sqlite_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/foodrule"
	"github.com/jaltszeimer/plantry/backend/internal/domain/slot"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// The rules keep their order and their empty parts; a replaced list leaves
// nothing of the old one, and a deleted slot takes its rules with it.
func TestFoodRuleRepo_RoundTrip(t *testing.T) {
	ctx := context.Background()
	db := testhelper.NewTestDB(t)
	slots := slot.NewService(sqlite.NewSlotRepo(db))
	lunch := slot.TimeSlot{NameKey: "slot.lunch", Icon: "sun", Active: true}
	require.NoError(t, slots.Create(ctx, &lunch))
	repo := sqlite.NewFoodRuleRepo(db)

	got, err := repo.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, got)

	rules := []foodrule.Rule{
		{Weekdays: []string{"mon", "fri"}, SlotID: lunch.ID, Food: "fish"},
		{Weekdays: []string{}, Want: true, Food: "Grüner Salat"},
	}
	require.NoError(t, repo.Replace(ctx, []foodrule.Rule{{Food: "meat"}}))
	require.NoError(t, repo.Replace(ctx, rules))
	got, err = repo.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, rules, got)

	require.NoError(t, slots.Delete(ctx, lunch.ID))
	got, err = repo.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, rules[1:], got)
}
