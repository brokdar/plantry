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
	"github.com/jaltszeimer/plantry/backend/internal/domain"
	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

func namedLeaf(t *testing.T, repo *sqlite.FoodRepo, name string, names food.Names) *food.Food {
	t.Helper()
	src := food.SourceManual
	f := &food.Food{Name: name, Names: names, Kind: food.KindLeaf, Source: &src}
	require.NoError(t, repo.Create(context.Background(), f))
	return f
}

func saveLocale(t *testing.T, conn *sql.DB, locale string) {
	t.Helper()
	repo := sqlite.NewProfileRepo(conn)
	p, err := repo.Get(context.Background())
	require.NoError(t, err)
	p.Locale = locale
	_, err = repo.Update(context.Background(), p)
	require.NoError(t, err)
}

// TestFoodNames_BelongToOneLeaf: the database refuses a second leaf with a
// name another has in either language, in any case, also written past the
// repository; a source name may be shared.
func TestFoodNames_BelongToOneLeaf(t *testing.T) {
	ctx := context.Background()
	conn := testhelper.NewTestDB(t)
	repo := sqlite.NewFoodRepo(conn)
	oil := namedLeaf(t, repo, "Oil", food.Names{"de": "Öl", "en": "Oil", "source": "Oil, canola"})
	other := namedLeaf(t, repo, "Rapeseed oil", food.Names{"en": "Rapeseed oil", "source": "Oil, canola"})

	src := food.SourceManual
	for _, name := range []string{"Oil", "oil", "Öl", "öl"} {
		err := repo.Create(ctx, &food.Food{Name: name, Kind: food.KindLeaf, Source: &src})
		require.ErrorIs(t, err, domain.ErrDuplicateName, name)
		id, err := repo.LeafIDByName(ctx, name)
		require.NoError(t, err)
		assert.Equal(t, oil.ID, id, name)

		_, err = conn.Exec(`INSERT INTO food_names (food_id, lang, name) VALUES (?, 'de', ?)`, other.ID, name)
		require.ErrorContains(t, err, "food name taken", name)
		_, err = conn.Exec(`UPDATE food_names SET name = ? WHERE food_id = ? AND lang = 'en'`, name, other.ID)
		require.ErrorContains(t, err, "food name taken", name)
		_, err = conn.Exec(`UPDATE foods SET name = ? WHERE id = ?`, name, other.ID)
		require.Error(t, err, name)
	}

	other.Names = food.Names{"de": "öl"}
	require.ErrorIs(t, repo.Update(ctx, other), domain.ErrDuplicateName)
	got, err := repo.Get(ctx, other.ID)
	require.NoError(t, err)
	assert.Equal(t, food.Names{"en": "Rapeseed oil", "source": "Oil, canola"}, got.Names, "the refused edit changed nothing")

	// One food may have the same word in both languages.
	namedLeaf(t, repo, "Avocado", food.Names{"de": "Avocado", "en": "Avocado"})
	// A recipe may be called like a food.
	portions := 2.0
	require.NoError(t, repo.Create(ctx, &food.Food{Name: "Öl", Kind: food.KindComposed, ReferencePortions: &portions}))
}

// TestFoodNames_TakenTranslationIsLeftOut: a new leaf does without a
// translation another food has; only its displayed name must be free.
func TestFoodNames_TakenTranslationIsLeftOut(t *testing.T) {
	repo := sqlite.NewFoodRepo(testhelper.NewTestDB(t))
	namedLeaf(t, repo, "Red pepper", food.Names{"de": "Paprika", "en": "Red pepper"})
	spice := namedLeaf(t, repo, "Paprika powder", food.Names{"de": "Paprika", "en": "Paprika powder"})
	assert.Equal(t, food.Names{"en": "Paprika powder"}, spice.Names)
}

// TestFoodNames_FollowTheLocale: a new locale displays every leaf that has a
// name in that language by it, and back; a name the user edited stays.
func TestFoodNames_FollowTheLocale(t *testing.T) {
	ctx := context.Background()
	conn := testhelper.NewTestDB(t)
	repo := sqlite.NewFoodRepo(conn)
	saveLocale(t, conn, "de")
	onion := namedLeaf(t, repo, "Onion", food.Names{"de": "Zwiebel", "en": "Onion"})
	carrot := namedLeaf(t, repo, "Möhre", food.Names{"de": "Möhre", "en": "Carrot"})
	schmand := namedLeaf(t, repo, "Schmand", nil)
	carrot.Name = "Karotte"
	require.NoError(t, repo.Update(ctx, carrot))

	shown := func() []string {
		var out []string
		for _, f := range []*food.Food{onion, carrot, schmand} {
			got, err := repo.Get(ctx, f.ID)
			require.NoError(t, err)
			out = append(out, got.Name)
		}
		return out
	}
	assert.Equal(t, []string{"Zwiebel", "Karotte", "Schmand"}, shown())
	saveLocale(t, conn, "en")
	assert.Equal(t, []string{"Onion", "Carrot", "Schmand"}, shown())
	saveLocale(t, conn, "de")
	assert.Equal(t, []string{"Zwiebel", "Karotte", "Schmand"}, shown())
}

// TestFoodRepo_List_FindsByAnyName: search finds a leaf by its name in the
// other language and by its original one, and the list carries the names.
func TestFoodRepo_List_FindsByAnyName(t *testing.T) {
	ctx := context.Background()
	repo := sqlite.NewFoodRepo(testhelper.NewTestDB(t))
	egg := namedLeaf(t, repo, "Egg", food.Names{"de": "Hühner-Ei Öko", "en": "Egg", "source": "Egg, whole, raw, fresh"})
	namedLeaf(t, repo, "Flour", food.Names{"de": "Mehl", "en": "Flour"})
	for _, search := range []string{"egg", "hühner", "öko", "whole raw", "Fresh"} {
		res, err := repo.List(ctx, food.ListQuery{Search: search, Limit: 10})
		require.NoError(t, err)
		require.Equal(t, 1, res.Total, search)
		assert.Equal(t, egg.ID, res.Items[0].ID, search)
		assert.Equal(t, egg.Names, res.Items[0].Names)
	}
	// The words of one name count together, not across names.
	res, err := repo.List(ctx, food.ListQuery{Search: "öko whole", Limit: 10})
	require.NoError(t, err)
	assert.Zero(t, res.Total)
}

// TestMigration00084_FoodNames: a library with foods in both languages and
// names that differ only in case migrates; a leaf the table knows gets its
// translation unless another leaf has it, and the rest keep their one name.
func TestMigration00084_FoodNames(t *testing.T) {
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration84.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	testhelper.MigrateTo(t, conn, 82)
	mustExec(t, conn, `UPDATE user_profile SET locale = 'de' WHERE id = 1`)
	mustExec(t, conn, `INSERT INTO foods (id, name, kind, source) VALUES
		(1, 'Garlic', 'leaf', 'fdc'), (2, 'Onion', 'leaf', 'fdc'), (3, 'Zwiebel', 'leaf', 'manual'),
		(4, 'Paprika', 'leaf', 'manual'), (5, 'Omas Gewürz', 'leaf', 'manual'),
		(6, 'carrot', 'leaf', 'manual'), (7, 'Carrot', 'leaf', 'manual')`)
	mustExec(t, conn, `INSERT INTO foods (id, name, kind, reference_portions) VALUES (8, 'Shallot', 'composed', 2)`)

	testhelper.MigrateTo(t, conn, 84)
	require.NoError(t, goose.DownTo(conn, "migrations", 82))
	require.NoError(t, goose.UpTo(conn, "migrations", 84), "down and up again")

	// The repo reads foods and the profile as the newest schema has them.
	require.NoError(t, goose.Up(conn, "migrations"))
	ctx := context.Background()
	repo := sqlite.NewFoodRepo(conn)
	for id, want := range map[int64]food.Food{
		1: {Name: "Knoblauch", Names: food.Names{"de": "Knoblauch", "en": "Garlic"}},
		2: {Name: "Onion"}, 3: {Name: "Zwiebel"},
		4: {Name: "Paprika"}, 5: {Name: "Omas Gewürz"},
		6: {Name: "carrot"}, 7: {Name: "Carrot"},
		8: {Name: "Shallot"},
	} {
		got, err := repo.Get(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, want.Name, got.Name)
		assert.Equal(t, want.Names, got.Names, want.Name)
	}
	carrot, err := repo.Get(ctx, 7)
	require.NoError(t, err)
	require.NoError(t, repo.Update(ctx, carrot), "a leaf from before the rule still saves")
}

// TestFoodNames_LookupByIDsCarriesTheNames: the batch lookup the tree and the
// planner load leaves with carries their names, which the diet class reads
// (a German name that says nothing, a database name that does).
func TestFoodNames_LookupByIDsCarriesTheNames(t *testing.T) {
	ctx := context.Background()
	repo := sqlite.NewFoodRepo(testhelper.NewTestDB(t))
	leaf := namedLeaf(t, repo, "Zorbelbrust", food.Names{"de": "Zorbelbrust", "source": "Pork, cured, bacon, unprepared"})
	got, err := repo.LookupByIDs(ctx, []int64{leaf.ID})
	require.NoError(t, err)
	assert.Equal(t, "Pork, cured, bacon, unprepared", got[leaf.ID].Names["source"])
	nodes := map[int64]*food.Food{leaf.ID: got[leaf.ID]}
	food.SetDietClasses(nodes)
	assert.Equal(t, "omnivore", string(nodes[leaf.ID].DietClass))
}
