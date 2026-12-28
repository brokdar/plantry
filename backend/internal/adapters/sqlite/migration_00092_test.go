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

// Migration 00092 adds the days in a row a slot eats one dish: every existing
// slot leaves that to the planner, as before, and keeps the rest of its row.
func TestMigration00092_SlotSameDishDays(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration92.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	testhelper.MigrateTo(t, conn, 91)
	res, err := conn.ExecContext(ctx, `INSERT INTO time_slots (name_key, icon, sort_order, active, kind, band_min_pct, band_max_pct) VALUES ('slot.tea', 'cup', 7, 1, 'light', 5, 12)`)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)

	testhelper.MigrateTo(t, conn, 92)

	var kind string
	var days int
	var lo float64
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT kind, band_min_pct, same_dish_days FROM time_slots WHERE id = ?`, id).Scan(&kind, &lo, &days))
	assert.Zero(t, days, "the planner decides, as before")
	assert.Equal(t, "light", kind)
	assert.InDelta(t, 5, lo, 0)

	for days, ok := range map[int]bool{-1: false, 0: true, 1: false, 2: true, 5: true, 6: false} {
		_, err = conn.ExecContext(ctx, `UPDATE time_slots SET same_dish_days = ? WHERE id = ?`, days, id)
		assert.Equal(t, ok, err == nil, "%d days: %v", days, err)
	}
}
