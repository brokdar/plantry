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
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// Migration 00093 adds the user's word on an ingredient's allergens: every
// existing food comes through with nothing said and its own data unchanged,
// and going down takes only the words.
func TestMigration00093_FoodAllergens(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration93.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	testhelper.MigrateTo(t, conn, 92)
	res, err := conn.ExecContext(ctx, `INSERT INTO foods (name, kind, source, kcal_100g, diet_class) VALUES ('Ketchup', 'leaf', 'manual', 110, 'vegan')`)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)

	testhelper.MigrateTo(t, conn, 93)
	repo := sqlite.NewFoodRepo(conn)
	f, err := repo.Get(ctx, id)
	require.NoError(t, err)
	assert.Empty(t, f.AllergenWords, "nothing is said about an existing food")
	assert.InDelta(t, 110, *f.Kcal100g, 0)

	yes := true
	_, err = repo.SetAllergens(ctx, id, map[string]*bool{"celery": &yes})
	require.NoError(t, err)
	for _, bad := range []string{
		`INSERT INTO food_allergens (food_id, code, holds) VALUES (?, 'celery', 0)`,
		`INSERT INTO food_allergens (food_id, code, holds) VALUES (?, 'nuts', 2)`,
		`INSERT INTO food_allergens (food_id, code, holds) VALUES (?, '', 1)`,
		`INSERT INTO food_allergens (food_id, code, holds) VALUES (? + 1000, 'nuts', 1)`,
	} {
		_, err = conn.ExecContext(ctx, bad, id)
		require.Error(t, err, bad)
	}

	require.NoError(t, goose.DownTo(conn, "migrations", 92))
	var name string
	var kcal float64
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT name, kcal_100g FROM foods WHERE id = ?`, id).Scan(&name, &kcal))
	assert.Equal(t, "Ketchup", name)
	assert.InDelta(t, 110, kcal, 0)
	var tables int
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'food_allergens'`).Scan(&tables))
	assert.Zero(t, tables)

	testhelper.MigrateTo(t, conn, 93)
}
