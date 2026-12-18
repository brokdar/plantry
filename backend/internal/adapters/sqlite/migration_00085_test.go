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

// Migration 00085 (plan redesign D4): the plan keeps no ledger. "Done
// cooking" (cook_sessions.cooked_at) and the not_eaten rating go; loved and
// disliked ratings stay. Down brings the column back empty.
func TestMigration00085_NoLedger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration85.db")
	conn, err := sql.Open("sqlite", testhelper.DSN(path))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	require.NoError(t, goose.UpTo(conn, "migrations", 84))
	ctx := context.Background()
	for _, q := range []string{
		`INSERT INTO time_slots (id, name_key, icon, sort_order, active) VALUES (1, 'slot.dinner', 'moon', 0, 1)`,
		`INSERT INTO foods (id, name, kind, role, reference_portions) VALUES (1, 'Chili', 'composed', 'main', 4)`,
		`INSERT INTO cook_sessions (id, food_id, cook_date, cook_slot_id, portions, cooked_at) VALUES (1, 1, '2026-11-02', 1, 4, '2026-11-02 18:00:00')`,
		`INSERT INTO plates (id, slot_id, date) VALUES (1, 1, '2026-11-02'), (2, 1, '2026-11-03'), (3, 1, '2026-11-04')`,
		`INSERT INTO plate_feedback (plate_id, status) VALUES (1, 'loved'), (2, 'not_eaten'), (3, 'disliked')`,
	} {
		_, err := conn.ExecContext(ctx, q)
		require.NoError(t, err, q)
	}

	require.NoError(t, goose.UpTo(conn, "migrations", 85))
	assert.Equal(t, map[int64]string{1: "loved", 3: "disliked"}, feedbackStatuses(t, conn))
	assert.False(t, columnExists(t, conn, "cook_sessions", "cooked_at"))
	var portions float64
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT portions FROM cook_sessions WHERE id = 1`).Scan(&portions))
	assert.InDelta(t, 4, portions, 1e-9, "the batch stays")
	_, err = conn.ExecContext(ctx, `INSERT INTO plate_feedback (plate_id, status) VALUES (2, 'not_eaten')`)
	require.Error(t, err, "not_eaten is no status any more")

	require.NoError(t, goose.DownTo(conn, "migrations", 84))
	assert.True(t, columnExists(t, conn, "cook_sessions", "cooked_at"))
	assert.Equal(t, map[int64]string{1: "loved", 3: "disliked"}, feedbackStatuses(t, conn))
	_, err = conn.ExecContext(ctx, `INSERT INTO plate_feedback (plate_id, status) VALUES (2, 'not_eaten')`)
	require.NoError(t, err)
}

func feedbackStatuses(t *testing.T, conn *sql.DB) map[int64]string {
	t.Helper()
	rows, err := conn.Query(`SELECT plate_id, status FROM plate_feedback`)
	require.NoError(t, err)
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var s string
		require.NoError(t, rows.Scan(&id, &s))
		out[id] = s
	}
	require.NoError(t, rows.Err())
	return out
}
