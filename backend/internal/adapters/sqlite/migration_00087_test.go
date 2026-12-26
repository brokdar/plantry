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

// Migration 00087 adds the accepted breaks, one row per window and issue
// key, and leaves the plan as it was.
func TestMigration00087_PlanIssueAccepts(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	conn, err := sql.Open("sqlite", testhelper.DSN(filepath.Join(t.TempDir(), "migration87.db")))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	testhelper.MigrateTo(t, conn, 86)
	_, err = conn.ExecContext(ctx, `INSERT INTO time_slots (name_key, icon, sort_order, active) VALUES ('slot.dinner', 'moon', 0, 1)`)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `INSERT INTO plates (date, slot_id, eaters) VALUES ('2030-01-07', 1, 2)`)
	require.NoError(t, err)

	testhelper.MigrateTo(t, conn, 87)

	var plates int
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT count(*) FROM plates`).Scan(&plates))
	assert.Equal(t, 1, plates, "the plan is untouched")

	put := func(key string, level any) error {
		_, err := conn.ExecContext(ctx, `INSERT INTO plan_issue_accepts (window_start, issue_key, level) VALUES ('2030-01-05', ?, ?)`, key, level)
		return err
	}
	require.NoError(t, put("H2|too_many_cook_occasions|2030-01-07|0", 1.0))
	require.NoError(t, put("H8|variety_repeat|2030-01-07|3|12", nil), "a rule without a measure has no level")
	require.Error(t, put("H2|too_many_cook_occasions|2030-01-07|0", 2.0), "one acceptance per window and key")
}
