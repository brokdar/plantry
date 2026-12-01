package sqlite_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"github.com/jaltszeimer/plantry/backend/db"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// Migration 00080 sets the goal a household meant when its numbers still
// equal the old Cut or Bulk preset; anything else keeps its goal and every
// stored number stays.
func TestMigration00080_GoalFromPreset(t *testing.T) {
	ctx := context.Background()
	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))

	open := func(t *testing.T, path string) *sql.DB {
		t.Helper()
		conn, err := sql.Open("sqlite", testhelper.DSN(path))
		require.NoError(t, err)
		conn.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}

	// Migrate once to 79, then give each case its own copy.
	base := open(t, filepath.Join(t.TempDir(), "migration80.db"))
	require.NoError(t, goose.UpTo(base, "migrations", 79))

	cases := []struct {
		name          string
		goal          string
		kcal, p, f, c float64
		want          string
	}{
		{"cut preset", "maintain", 1800, 35, 30, 35, "lose"},
		{"bulk preset", "maintain", 2700, 25, 25, 50, "gain"},
		{"maintain preset", "maintain", 2200, 30, 30, 40, "maintain"},
		{"cut numbers edited", "maintain", 1850, 35, 30, 35, "maintain"},
		{"chosen goal kept", "gain", 1800, 35, 30, 35, "gain"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "case.db")
			_, err := base.ExecContext(ctx, `VACUUM INTO ?`, path)
			require.NoError(t, err)
			conn := open(t, path)
			_, err = conn.ExecContext(ctx,
				`UPDATE user_profile SET goal = ?, kcal_target = ?, protein_pct = ?, fat_pct = ?, carbs_pct = ? WHERE id = 1`,
				tc.goal, tc.kcal, tc.p, tc.f, tc.c)
			require.NoError(t, err)

			require.NoError(t, goose.UpTo(conn, "migrations", 80))
			var goal string
			var kcal, p, f, c float64
			require.NoError(t, conn.QueryRowContext(ctx,
				`SELECT goal, kcal_target, protein_pct, fat_pct, carbs_pct FROM user_profile WHERE id = 1`).
				Scan(&goal, &kcal, &p, &f, &c))
			require.Equal(t, tc.want, goal)
			require.Equal(t, []float64{tc.kcal, tc.p, tc.f, tc.c}, []float64{kcal, p, f, c})
		})
	}
}
