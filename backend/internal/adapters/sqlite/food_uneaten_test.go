package sqlite_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// UneatenRecipes counts eating as FoodHistory does: plates in [since, today],
// pinned or not, rated or not (a planned meal is assumed eaten, plan redesign
// D1 and D4).
func TestFoodRepo_UneatenRecipes(t *testing.T) {
	db := testhelper.NewTestDB(t)
	exec := func(q string, args ...any) int64 {
		t.Helper()
		res, err := db.Exec(q, args...)
		require.NoError(t, err, q)
		id, err := res.LastInsertId()
		require.NoError(t, err)
		return id
	}
	slot := exec(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 0, 1)`)
	recipe := func(name string, role any) int64 {
		return exec(`INSERT INTO foods (name, kind, role, reference_portions) VALUES (?, 'composed', ?, 1)`, name, role)
	}
	eaten := recipe("Eaten", "main")
	early := recipe("Eaten before since", "main")
	late := recipe("Planned after today", "main")
	draft := recipe("An unpinned plate", "side_veg")
	disliked := recipe("Rated disliked", nil)
	never := recipe("Never", nil)
	cold := func(name string, noCook, minutes any) int64 {
		return exec(`INSERT INTO foods (name, kind, reference_portions, no_cook, cook_minutes) VALUES (?, 'composed', 1, ?, ?)`, name, noCook, minutes)
	}
	muesli, bread, toast := cold("Muesli", nil, 0), cold("Bread", 1, 10), cold("Toast", 0, 0)
	exec(`INSERT INTO foods (name, kind, source) VALUES ('Leaf', 'leaf', 'manual')`)
	plateOf := func(foodID int64, date, state string) int64 {
		p := exec(`INSERT INTO plates (slot_id, date, state) VALUES (?, ?, ?)`, slot, date, state)
		s := exec(`INSERT INTO cook_sessions (food_id, cook_date, cook_slot_id, portions, state) VALUES (?, ?, ?, 1, ?)`, foodID, date, slot, state)
		exec(`INSERT INTO plate_components (plate_id, food_id, portions, cook_session_id) VALUES (?, ?, 1, ?)`, p, foodID, s)
		return p
	}
	plateOf(eaten, "2026-10-20", "confirmed")
	plateOf(early, "2026-10-01", "confirmed")
	plateOf(late, "2026-11-05", "confirmed")
	plateOf(draft, "2026-10-19", "draft")
	p := plateOf(disliked, "2026-10-21", "confirmed")
	exec(`INSERT INTO plate_feedback (plate_id, status) VALUES (?, 'disliked')`, p)

	got, err := sqlite.NewFoodRepo(db).UneatenRecipes(context.Background(),
		time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))

	require.NoError(t, err)
	main, side := food.RoleMain, food.RoleSideVeg
	assert.Equal(t, []food.RecipeRole{
		{ID: early, Role: &main},
		{ID: late, Role: &main},
		{ID: never},
		{ID: muesli, NoHeat: true},
		{ID: bread, NoHeat: true},
		{ID: toast},
	}, got)
	assert.NotContains(t, got, food.RecipeRole{ID: eaten, Role: &main})
	assert.NotContains(t, got, food.RecipeRole{ID: draft, Role: &side}, "an unpinned plate was eaten too")
	assert.NotContains(t, got, food.RecipeRole{ID: disliked}, "a disliked plate was eaten too")
}
