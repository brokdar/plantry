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
	"github.com/jaltszeimer/plantry/backend/internal/domain/taste"
	"github.com/jaltszeimer/plantry/backend/internal/testhelper"
)

// Migration 00081 (one taste store): the profile's likes and dislikes tags
// become migrated signals as in 00068 (a tag 00068 moved already is
// skipped, an unmappable tag dropped), the Cuisines to explore become
// cuisine items to try (a learned item takes try and keeps its evidence, a
// stated one keeps its state), the setting and the preferences column go.
func TestMigration00081_OneTasteStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration81.db")
	conn, err := sql.Open("sqlite", testhelper.DSN(path))
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })

	goose.SetBaseFS(db.Migrations)
	require.NoError(t, goose.SetDialect("sqlite3"))
	testhelper.MigrateTo(t, conn, 80)
	mustExec(t, conn, `INSERT INTO foods (id, name, kind, source) VALUES (1, 'Coriander', 'leaf', 'manual')`)
	mustExec(t, conn, `UPDATE user_profile SET preferences = '{"likes": ["Thai", "Celebration"], "dislikes": ["coriander"], "prefers_quick_meals": true}' WHERE id = 1`)
	// 00068 moved coriander already: one migrated signal, not two.
	mustExec(t, conn, `INSERT INTO taste_signals (kind, level, key, weight, share, at) VALUES ('migrated', 'hero', 'coriander', -0.5, 1, '2026-01-01 00:00:00')`)
	mustExec(t, conn, `INSERT INTO taste_items (level, key, scope, window_start, source, polarity, pos_evidence, pos_n, neg_evidence, neg_n, created_at, updated_at) VALUES
		('hero', 'coriander', 'always', '', 'learned', NULL, 0, 0, -0.5, 1, '2026-01-01 00:00:00', '2026-01-01 00:00:00'),
		('cuisine', 'persian', 'always', '', 'learned', NULL, 1.2, 2, 0, 0, '2026-01-01 00:00:00', '2026-01-01 00:00:00'),
		('cuisine', 'mexican', 'always', '', 'user', 'rather_not', 0, 0, 0, 0, '2026-01-01 00:00:00', '2026-01-01 00:00:00')`)
	mustExec(t, conn, `INSERT INTO app_settings (key, value) VALUES ('discovery.cuisines', '["persian","mexican","middle eastern"]')`)

	testhelper.MigrateTo(t, conn, 81)

	items, err := sqlite.NewTasteRepo(conn).Items(context.Background())
	require.NoError(t, err)
	got := map[taste.Ref]taste.Item{}
	for _, it := range items {
		got[taste.Ref{Level: it.Level, Key: it.Key}] = it
	}
	assert.Len(t, got, 5, "thai, coriander, persian, mexican, middle eastern; celebration names nothing")

	thai := got[taste.Ref{Level: taste.LevelCuisine, Key: "thai"}]
	assert.Equal(t, taste.SourceLearned, thai.Source)
	assert.InDelta(t, taste.WeightMigrated, thai.Evidence.Pos, 1e-9, "a liked tag is one weak signal")
	assert.InDelta(t, -0.5, got[taste.Ref{Level: taste.LevelHero, Key: "coriander"}].Evidence.Neg, 1e-9, "moved by 00068 already")

	persian := got[taste.Ref{Level: taste.LevelCuisine, Key: "persian"}]
	assert.Equal(t, taste.SourceUser, persian.Source)
	assert.Equal(t, taste.Try, persian.Polarity)
	assert.InDelta(t, 1.2, persian.Evidence.Pos, 1e-9, "evidence kept")
	assert.Equal(t, taste.RatherNot, got[taste.Ref{Level: taste.LevelCuisine, Key: "mexican"}].Polarity, "a stated cuisine keeps its state and leaves the rotation")
	me := got[taste.Ref{Level: taste.LevelCuisine, Key: "middle_eastern"}]
	assert.Equal(t, taste.Try, me.Polarity)
	assert.Equal(t, taste.SourceUser, me.Source)

	var n int
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM app_settings WHERE key = 'discovery.cuisines'`).Scan(&n))
	assert.Zero(t, n, "the setting is gone")
	_, err = conn.Exec(`SELECT preferences FROM user_profile`)
	require.Error(t, err, "the column is gone")
	// The repo reads the profile as the newest schema has it.
	require.NoError(t, goose.Up(conn, "migrations"))
	_, err = sqlite.NewProfileRepo(conn).Get(context.Background())
	require.NoError(t, err)

	require.NoError(t, goose.DownTo(conn, "migrations", 80))
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM user_profile WHERE preferences = '{}'`).Scan(&n))
	assert.Equal(t, 1, n, "down brings the column back empty")
}
