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
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// Migration 00094 adds the standing food rules and leaves the meals and the plan
// as they were, up and down.
func TestMigration00094_FoodRules(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration94.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	exec := func(q string) error {
		_, err := conn.ExecContext(ctx, q)
		return err
	}
	count := func(table string) (n int) {
		require.NoError(t, conn.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n))
		return n
	}

	testhelper.MigrateTo(t, conn, 93)
	require.NoError(t, exec(`INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 0, 1)`))
	require.NoError(t, exec(`INSERT INTO plates (date, slot_id, eaters) VALUES ('2030-01-07', 1, 2)`))

	testhelper.MigrateTo(t, conn, 94)
	assert.Zero(t, count("food_rules"), "no household starts with a rule")
	require.NoError(t, exec(`INSERT INTO food_rules (position, weekdays, slot_id, want, food) VALUES (0, 'fri', 1, 0, 'fish'), (1, '', NULL, 1, 'vegetarian')`))
	require.Error(t, exec(`INSERT INTO food_rules (position, slot_id, want, food) VALUES (2, 99, 0, 'fish')`), "a meal that does not exist")
	require.Error(t, exec(`INSERT INTO food_rules (position, want, food) VALUES (2, 0, '')`), "a rule about nothing")

	require.NoError(t, goose.DownToContext(ctx, conn, "migrations", 93))
	require.Error(t, exec(`SELECT 1 FROM food_rules`))
	assert.Equal(t, 1, count("time_slots"))
	assert.Equal(t, 1, count("plates"), "the plan is untouched")
}
