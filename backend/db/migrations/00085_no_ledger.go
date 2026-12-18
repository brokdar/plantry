package migrations

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddMigrationContext(upNoLedger, downNoLedger)
}

// upNoLedger drops what the plan kept as a ledger (plan redesign D4): the
// "Done cooking" time of a batch (cook_sessions.cooked_at) and the "Didn't
// eat it" rating. not_eaten ratings are deleted; loved and disliked stay.
func upNoLedger(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`ALTER TABLE cook_sessions DROP COLUMN cooked_at`,
		`CREATE TABLE plate_feedback_new (
		    plate_id INTEGER PRIMARY KEY REFERENCES plates(id) ON DELETE CASCADE,
		    status   TEXT NOT NULL CHECK (status IN ('loved','disliked')),
		    note     TEXT,
		    rated_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`INSERT INTO plate_feedback_new (plate_id, status, note, rated_at)
		 SELECT plate_id, status, note, rated_at FROM plate_feedback WHERE status <> 'not_eaten'`,
		`DROP INDEX ix_plate_feedback_status`,
		`DROP TABLE plate_feedback`,
		`ALTER TABLE plate_feedback_new RENAME TO plate_feedback`,
		`CREATE INDEX ix_plate_feedback_status ON plate_feedback(status)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("00085: %w", err)
		}
	}
	return nil
}

// downNoLedger brings the column back empty and allows not_eaten again; the
// deleted ratings and cook times are not restored.
func downNoLedger(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{
		`ALTER TABLE cook_sessions ADD COLUMN cooked_at TEXT`,
		`CREATE TABLE plate_feedback_old (
		    plate_id INTEGER PRIMARY KEY REFERENCES plates(id) ON DELETE CASCADE,
		    status   TEXT NOT NULL CHECK (status IN ('loved','disliked','not_eaten')),
		    note     TEXT,
		    rated_at TEXT NOT NULL DEFAULT (datetime('now'))
		)`,
		`INSERT INTO plate_feedback_old (plate_id, status, note, rated_at)
		 SELECT plate_id, status, note, rated_at FROM plate_feedback`,
		`DROP INDEX ix_plate_feedback_status`,
		`DROP TABLE plate_feedback`,
		`ALTER TABLE plate_feedback_old RENAME TO plate_feedback`,
		`CREATE INDEX ix_plate_feedback_status ON plate_feedback(status)`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("00085 down: %w", err)
		}
	}
	return nil
}
