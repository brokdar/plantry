package migrations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/jaltszeimer/plantry/backend/internal/domain/taste"
)

func init() {
	goose.AddMigrationContext(upOneTasteStore, downOneTasteStore)
}

// upOneTasteStore makes the taste model the only taste store:
// MigrateOneTasteStore does the work.
func upOneTasteStore(ctx context.Context, tx *sql.Tx) error {
	return MigrateOneTasteStore(ctx, tx, time.Now().UTC())
}

// downOneTasteStore brings the column back empty; the moved data stays in
// the taste model.
func downOneTasteStore(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `ALTER TABLE user_profile ADD COLUMN preferences TEXT NOT NULL DEFAULT '{}'`)
	return err
}

// MigrateOneTasteStore moves the two old taste stores into the taste model
// and drops them:
//
//   - user_profile.preferences: plate feedback kept adding the plate's
//     component tags to likes and dislikes after 00068, and the chat's
//     record_preference wrote free keys. The likes and dislikes tags map as
//     in 00068 (migrateLegacyTags): a tag that is a label and names a
//     cuisine, technique, format or taste word of the vocabularies, or a
//     leaf food (a hero), becomes one migrated signal of
//     taste.WeightMigrated (+ for likes, - for dislikes) on that item; a
//     tag 00068 moved already is skipped; every other tag and every other
//     key is dropped with the column.
//   - the discovery.cuisines setting (Cuisines to explore): each name
//     becomes the cuisine item of its key (taste.NormKey) with the user's
//     polarity try, which the daily idea rotates through. A learned item
//     of that cuisine keeps its evidence and takes try; a cuisine the user
//     already stated (love or rather not) keeps that state, so a cuisine
//     marked rather not leaves the rotation. The setting row is deleted.
func MigrateOneTasteStore(ctx context.Context, tx *sql.Tx, now time.Time) error {
	var preferences string
	err := tx.QueryRowContext(ctx, `SELECT preferences FROM user_profile WHERE id = 1`).Scan(&preferences)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return fmt.Errorf("00081: read profile: %w", err)
	default:
		if err := migrateLegacyTags(ctx, tx, preferences, now); err != nil {
			return fmt.Errorf("00081: %w", err)
		}
	}
	if err := migrateTryCuisines(ctx, tx, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE user_profile DROP COLUMN preferences`); err != nil {
		return fmt.Errorf("00081: drop preferences: %w", err)
	}
	return nil
}

func migrateTryCuisines(ctx context.Context, tx *sql.Tx, now time.Time) error {
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = 'discovery.cuisines'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("00081: read cuisines: %w", err)
	}
	var names []string
	// A value the setting's validation never let in is dropped.
	_ = json.Unmarshal([]byte(raw), &names)
	at := now.Format("2006-01-02 15:04:05")
	for _, n := range names {
		key := taste.NormKey(n)
		if key == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO taste_items (level, key, scope, window_start, source, polarity, created_at, updated_at)
			VALUES (?, ?, 'always', '', ?, ?, ?, ?)
			ON CONFLICT (level, key, scope, window_start) DO UPDATE SET
				source = excluded.source, polarity = excluded.polarity
			WHERE taste_items.source = ?`,
			string(taste.LevelCuisine), key, string(taste.SourceUser), string(taste.Try), at, at, string(taste.SourceLearned)); err != nil {
			return fmt.Errorf("00081: cuisine %q: %w", key, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM app_settings WHERE key = 'discovery.cuisines'`); err != nil {
		return fmt.Errorf("00081: delete cuisines setting: %w", err)
	}
	return nil
}
