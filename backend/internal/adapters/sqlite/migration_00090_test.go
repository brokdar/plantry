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

// Migration 00090 adds the minutes per day: an existing household has none,
// its kitchen stays as it was, and only seven values or none are stored.
func TestMigration00090_MinutesByDay(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration90.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	testhelper.MigrateTo(t, conn, 89)
	_, err = conn.ExecContext(ctx, `UPDATE user_profile SET minutes_weekday = 25, cook_days = 68 WHERE id = 1`)
	require.NoError(t, err)

	testhelper.MigrateTo(t, conn, 90)

	var byDay string
	var minutes, days int
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT minutes_by_day, minutes_weekday, cook_days FROM user_profile WHERE id = 1`).Scan(&byDay, &minutes, &days))
	assert.Equal(t, "[]", byDay, "the weekday and weekend minutes count, as before")
	assert.Equal(t, 25, minutes)
	assert.Equal(t, 68, days)

	set := func(v string) error {
		_, err := conn.ExecContext(ctx, `UPDATE user_profile SET minutes_by_day = ? WHERE id = 1`, v)
		return err
	}
	require.NoError(t, set(`[15,15,90,15,15,60,90]`))
	require.NoError(t, set(`[]`))
	require.Error(t, set(`[15,15]`), "seven or none")
	require.Error(t, set(`soon`))
}
