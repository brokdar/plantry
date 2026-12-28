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

// Migration 00089 adds the cooking days: an existing household cooks on
// every day, its kitchen stays as it was, and no day at all is refused.
func TestMigration00089_CookDays(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration89.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	testhelper.MigrateTo(t, conn, 88)
	_, err = conn.ExecContext(ctx, `UPDATE user_profile SET minutes_weekday = 25, minutes_count = 'total' WHERE id = 1`)
	require.NoError(t, err)

	testhelper.MigrateTo(t, conn, 89)

	var days, minutes int
	var count string
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT cook_days, minutes_weekday, minutes_count FROM user_profile WHERE id = 1`).Scan(&days, &minutes, &count))
	assert.Equal(t, 127, days, "every day of the week cooks, as before")
	assert.Equal(t, 25, minutes)
	assert.Equal(t, "total", count)

	set := func(v int) error {
		_, err := conn.ExecContext(ctx, `UPDATE user_profile SET cook_days = ? WHERE id = 1`, v)
		return err
	}
	require.NoError(t, set(0b1001000), "Thursday and Sunday")
	require.Error(t, set(0), "at least one cooking day")
	require.Error(t, set(128))
}
