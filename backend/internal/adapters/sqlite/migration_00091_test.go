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

// Migration 00091 adds whether a batch may feed a slot's meal: every existing
// slot takes batches, as before, and keeps the rest of its row.
func TestMigration00091_SlotTakesBatch(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration91.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	testhelper.MigrateTo(t, conn, 90)
	res, err := conn.ExecContext(ctx, `INSERT INTO time_slots (name_key, icon, sort_order, active, kind, band_min_pct, band_max_pct) VALUES ('slot.tea', 'cup', 7, 1, 'light', 5, 12)`)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)

	testhelper.MigrateTo(t, conn, 91)

	var kind string
	var takes int
	var lo float64
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT kind, band_min_pct, takes_batch FROM time_slots WHERE id = ?`, id).Scan(&kind, &lo, &takes))
	assert.Equal(t, 1, takes, "a batch feeds the meal, as before")
	assert.Equal(t, "light", kind)
	assert.InDelta(t, 5, lo, 0)

	_, err = conn.ExecContext(ctx, `UPDATE time_slots SET takes_batch = 0 WHERE id = ?`, id)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `UPDATE time_slots SET takes_batch = 2 WHERE id = ?`, id)
	require.Error(t, err, "yes or no")
}
