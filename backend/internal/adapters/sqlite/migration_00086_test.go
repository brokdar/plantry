package sqlite_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"

	"github.com/jaltszeimer/plantry/backend/db"
	_ "github.com/jaltszeimer/plantry/backend/db/migrations"

	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// openDBAt00085WithSlots opens a fresh SQLite file migrated to 00085 holding
// slots 1 (a plate on it) and 7 (an override and a default on it).
func openDBAt00085WithSlots(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "migration86.db")
	conn, err := sql.Open("sqlite", testhelper.DSN(path))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	testhelper.MigrateTo(t, conn, 85)
	mustExec(t, conn, `DELETE FROM time_slots`)
	mustExec(t, conn, `INSERT INTO time_slots (id, name_key, icon, kind, band_min_pct, band_max_pct, active) VALUES (1, 'slot.dinner', 'moon', 'meal', 20, 40, 1)`)
	mustExec(t, conn, `INSERT INTO time_slots (id, name_key, icon, active) VALUES (7, 'slot.snack', 'apple', 0)`)
	mustExec(t, conn, `INSERT INTO plates (id, slot_id, date) VALUES (3, 1, '2026-11-02')`)
	mustExec(t, conn, `INSERT INTO availability_defaults (weekday, slot_id, mode) VALUES (0, 7, 'none')`)
	mustExec(t, conn, `INSERT INTO availability_overrides (date, slot_id, mode) VALUES ('2026-11-02', 7, 'none')`)
	return conn
}

// The rebuild keeps every slot and every row that names one.
func TestMigration00086_RebuildKeepsSlotsAndChildren(t *testing.T) {
	conn := openDBAt00085WithSlots(t)
	testhelper.MigrateTo(t, conn, 86)

	assert.Equal(t, "1|slot.dinner|moon|0|1|meal|20.0|40.0;7|slot.snack|apple|0|0|meal|null|null",
		queryString(t, conn, `SELECT group_concat(id || '|' || name_key || '|' || icon || '|' || sort_order || '|' || active || '|' || kind || '|' || COALESCE(band_min_pct, 'null') || '|' || COALESCE(band_max_pct, 'null'), ';')
			FROM (SELECT * FROM time_slots ORDER BY id)`))
	assert.Equal(t, "3|1", queryString(t, conn, `SELECT id || '|' || slot_id FROM plates`))
	assert.Equal(t, "1", queryString(t, conn, `SELECT COUNT(*) FROM availability_defaults WHERE slot_id = 7`))
	assert.Equal(t, "1", queryString(t, conn, `SELECT COUNT(*) FROM availability_overrides WHERE slot_id = 7`))

	var fk int
	require.NoError(t, conn.QueryRow(`PRAGMA foreign_keys`).Scan(&fk))
	assert.Equal(t, 1, fk, "foreign keys are back on")

	_, err := conn.Exec(`DELETE FROM time_slots WHERE id = 1`)
	require.Error(t, err, "a slot with a plate is still restricted")
	mustExec(t, conn, `DELETE FROM time_slots WHERE id = 7`)
	assert.Equal(t, "0", queryString(t, conn, `SELECT COUNT(*) FROM availability_overrides`), "overrides still cascade from the rebuilt table")
	assert.Equal(t, "0", queryString(t, conn, `SELECT COUNT(*) FROM availability_defaults`))
}

// AUTOINCREMENT: a deleted highest id is never handed out again.
func TestMigration00086_NoIDReuse(t *testing.T) {
	conn := openDBAt00085WithSlots(t)
	testhelper.MigrateTo(t, conn, 86)

	mustExec(t, conn, `DELETE FROM time_slots WHERE id = 7`)
	res, err := conn.Exec(`INSERT INTO time_slots (name_key, icon) VALUES ('slot.new', 'sun')`)
	require.NoError(t, err)
	id, err := res.LastInsertId()
	require.NoError(t, err)
	assert.Equal(t, int64(8), id, "slot 7 is not reused")
}

func TestMigration00086_DownUpRoundTrips(t *testing.T) {
	conn := openDBAt00085WithSlots(t)
	testhelper.MigrateTo(t, conn, 86)
	require.NoError(t, goose.DownTo(conn, "migrations", 85))
	assert.Equal(t, "2", queryString(t, conn, `SELECT COUNT(*) FROM time_slots`))
	testhelper.MigrateTo(t, conn, 86)
	assert.Equal(t, "2", queryString(t, conn, `SELECT COUNT(*) FROM time_slots`))
}
