package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/db"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite"
	"github.com/jaltszeimer/plantry/backend/internal/adapters/sqlite/sqlcgen"
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/domain/kitchen"
	"github.com/jaltszeimer/plantry/backend/internal/domain/profile"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

func TestKitchenSettings_DefaultsAndRoundTrip(t *testing.T) {
	conn := testhelper.NewTestDB(t)
	svc := profile.NewService(sqlite.NewProfileRepo(conn))
	ctx := context.Background()

	p, err := svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, profile.Kitchen{
		MinutesWeekday: 30, MinutesWeekend: 60, MinutesCount: profile.CountPreparation, CookDays: []int{0, 1, 2, 3, 4, 5, 6},
		Equipment: []string{"oven", "stovetop"},
	}, p.Kitchen)

	want := profile.Kitchen{
		MinutesWeekday: 25, MinutesWeekend: 90, MinutesCount: profile.CountTotal, CookDays: []int{2, 6}, Skill: profile.SkillConfident,
		Equipment: []string{"oven", "wok"}, Heat: profile.HeatHot,
	}
	got, err := svc.UpdateKitchen(ctx, want)
	require.NoError(t, err)
	assert.Equal(t, want, got.Kitchen)

	// A save without the cooking days keeps them; the order sent does not matter.
	keep := want
	keep.CookDays = nil
	got, err = svc.UpdateKitchen(ctx, keep)
	require.NoError(t, err)
	assert.Equal(t, []int{2, 6}, got.Kitchen.CookDays)
	keep.CookDays = []int{6, 0}
	got, err = svc.UpdateKitchen(ctx, keep)
	require.NoError(t, err)
	assert.Equal(t, []int{0, 6}, got.Kitchen.CookDays)
	got, err = svc.UpdateKitchen(ctx, want)
	require.NoError(t, err)
	assert.Equal(t, want, got.Kitchen)

	// Minutes per day: a save without them (nil) keeps them, an empty list
	// clears them.
	want.MinutesByDay = []int{15, 15, 90, 15, 15, 60, 90}
	got, err = svc.UpdateKitchen(ctx, want)
	require.NoError(t, err)
	assert.Equal(t, want, got.Kitchen)
	keep = want
	keep.MinutesByDay = nil
	got, err = svc.UpdateKitchen(ctx, keep)
	require.NoError(t, err)
	assert.Equal(t, want.MinutesByDay, got.Kitchen.MinutesByDay)
	keep.MinutesByDay = []int{}
	got, err = svc.UpdateKitchen(ctx, keep)
	require.NoError(t, err)
	assert.Nil(t, got.Kitchen.MinutesByDay)
	_, err = svc.UpdateKitchen(ctx, want)
	require.NoError(t, err)

	// The planning-preference save leaves the kitchen alone.
	_, err = svc.Replace(ctx, profile.ReplaceInput{Profile: profile.Profile{Locale: "de"}})
	require.NoError(t, err)
	p, err = svc.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, want, p.Kitchen)
}

func TestKitchenSettings_Validation(t *testing.T) {
	svc := profile.NewService(sqlite.NewProfileRepo(testhelper.NewTestDB(t)))
	ok := profile.Kitchen{MinutesWeekday: 30, MinutesWeekend: 60, Equipment: []string{"oven"}}
	for name, mutate := range map[string]func(*profile.Kitchen){
		"minutes low":   func(k *profile.Kitchen) { k.MinutesWeekday = 4 },
		"minutes high":  func(k *profile.Kitchen) { k.MinutesWeekend = 481 },
		"minutes count": func(k *profile.Kitchen) { k.MinutesCount = "active" },
		"skill":         func(k *profile.Kitchen) { k.Skill = "chef" },
		"heat":          func(k *profile.Kitchen) { k.Heat = "lava" },
		"unknown tool":  func(k *profile.Kitchen) { k.Equipment = []string{"deep_fryer"} },
		"repeated tool": func(k *profile.Kitchen) { k.Equipment = []string{"oven", "oven"} },
		"no cook day":   func(k *profile.Kitchen) { k.CookDays = []int{} },
		"unknown day":   func(k *profile.Kitchen) { k.CookDays = []int{7} },
		"negative day":  func(k *profile.Kitchen) { k.CookDays = []int{-1} },
		"repeated day":  func(k *profile.Kitchen) { k.CookDays = []int{2, 2} },
		"six days":      func(k *profile.Kitchen) { k.MinutesByDay = []int{30, 30, 30, 30, 30, 30} },
		"eight days":    func(k *profile.Kitchen) { k.MinutesByDay = []int{30, 30, 30, 30, 30, 30, 30, 30} },
		"a day at 0":    func(k *profile.Kitchen) { k.MinutesByDay = []int{30, 0, 30, 30, 30, 30, 30} },
		"a day at 481":  func(k *profile.Kitchen) { k.MinutesByDay = []int{30, 30, 30, 30, 30, 30, 481} },
	} {
		t.Run(name, func(t *testing.T) {
			k := ok
			mutate(&k)
			_, err := svc.UpdateKitchen(context.Background(), k)
			assert.ErrorIs(t, err, domain.ErrInvalidKitchen)
		})
	}
}

func TestKitchenLists_BasicsAndNeverItems(t *testing.T) {
	conn := testhelper.NewTestDB(t)
	repo := sqlite.NewKitchenRepo(conn)
	svc := kitchen.NewService(repo)
	ctx := context.Background()
	mustExec(t, conn, `INSERT INTO foods (id, name, kind, source) VALUES (1, 'Zimt', 'leaf', 'manual'), (2, 'Apfel', 'leaf', 'manual')`)

	require.NoError(t, svc.AddBasic(ctx, 1))
	require.NoError(t, svc.AddBasic(ctx, 1), "idempotent")
	require.NoError(t, svc.AddBasic(ctx, 2))
	got, err := svc.Basics(ctx)
	require.NoError(t, err)
	assert.Equal(t, []kitchen.Food{{ID: 2, Name: "Apfel"}, {ID: 1, Name: "Zimt"}}, got)

	assert.ErrorIs(t, svc.AddBasic(ctx, 99), domain.ErrNotFound)
	require.NoError(t, svc.RemoveBasic(ctx, 1))
	require.NoError(t, svc.RemoveBasic(ctx, 1), "absent is fine")

	require.NoError(t, repo.AddNeverItem(ctx, 2))
	assert.ErrorIs(t, repo.AddNeverItem(ctx, 99), domain.ErrNotFound)
	never, err := repo.NeverItems(ctx)
	require.NoError(t, err)
	assert.Equal(t, []kitchen.Food{{ID: 2, Name: "Apfel"}}, never)

	// Deleting a food drops its references.
	mustExec(t, conn, `DELETE FROM foods WHERE id = 2`)
	got, err = svc.Basics(ctx)
	require.NoError(t, err)
	assert.Empty(t, got)
	never, err = repo.NeverItems(ctx)
	require.NoError(t, err)
	assert.Empty(t, never)
	require.NoError(t, repo.RemoveNeverItem(ctx, 2))
}

// Migration 00059 prefills the basics from the catalogue's leaves by name and
// leaves other foods (and a recipe called Salz) out.
func TestMigration00059_PrefillsBasicsFromCatalogue(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration59.db")
	conn, err := sql.Open("sqlite", testhelper.DSN(path))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	testhelper.MigrateTo(t, conn, 58)
	mustExec(t, conn, `INSERT INTO foods (id, name, kind, source) VALUES
		(1, 'Salz', 'leaf', 'manual'), (2, 'Olive Oil', 'leaf', 'manual'), (3, 'Gurke', 'leaf', 'manual'), (4, 'Paprikapulver', 'leaf', 'manual')`)
	mustExec(t, conn, `INSERT INTO foods (id, name, kind, reference_portions) VALUES (5, 'Sugar', 'composed', 2)`)
	testhelper.MigrateTo(t, conn, 59)

	rows, err := conn.Query(`SELECT food_id FROM basics_at_home ORDER BY food_id`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	assert.Equal(t, []int64{1, 2, 4}, ids)
}

// KIT-4 on a fresh install: a leaf created later with a basic's name joins the
// basics; one the user removed is not brought back by matching.
func TestBasics_NewLeafJoinsAndRemovalSticks(t *testing.T) {
	conn := testhelper.NewTestDB(t)
	ctx := context.Background()
	foods := sqlite.NewFoodRepo(conn)
	svc := kitchen.NewService(sqlite.NewKitchenRepo(conn))

	manual := food.SourceManual
	salt := &food.Food{Name: "Salz", Kind: food.KindLeaf, Source: &manual}
	require.NoError(t, foods.Create(ctx, salt))
	require.NoError(t, foods.Create(ctx, &food.Food{Name: "Gurke", Kind: food.KindLeaf, Source: &manual}))

	got, err := svc.Basics(ctx)
	require.NoError(t, err)
	assert.Equal(t, []kitchen.Food{{ID: salt.ID, Name: "Salz"}}, got)

	require.NoError(t, svc.RemoveBasic(ctx, salt.ID))
	require.NoError(t, sqlcgen.New(conn).MatchBasicAtHome(ctx, salt.ID), "rematch")
	got, err = svc.Basics(ctx)
	require.NoError(t, err)
	assert.Empty(t, got)

	require.NoError(t, svc.AddBasic(ctx, salt.ID), "explicit add undoes the removal")
	got, err = svc.Basics(ctx)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}
