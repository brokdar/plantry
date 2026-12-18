package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3"
)

func init() {
	goose.AddMigrationNoTxContext(upTimeSlotsAutoincrement, downTimeSlotsAutoincrement)
}

// upTimeSlotsAutoincrement rebuilds time_slots with AUTOINCREMENT so SQLite
// never hands a deleted slot's id to a new one: an undo token, a plate event
// or a cook session that names the old slot would otherwise name the new,
// unrelated one (an Undo then fails as "edited since" on a cell that only
// shares its id).
//
// Same safe rebuild as 00033: foreign keys off on a pinned connection (with
// keys on, DROP TABLE time_slots would cascade-delete the availability rows
// and fail on the plates that restrict it), the copy in one transaction,
// foreign_key_check before the commit. time_slots has no index or trigger.
func upTimeSlotsAutoincrement(ctx context.Context, db *sql.DB) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("00086: pin connection: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("00086: foreign keys off: %w", err)
	}
	defer func() {
		if _, onErr := conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys = ON`); onErr != nil {
			err = errors.Join(err, fmt.Errorf("00086: foreign keys on: %w", onErr))
		}
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("00086: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	for _, s := range timeSlotsAutoincrementUp {
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("00086: %w", err)
		}
	}
	if err := checkForeignKeys(ctx, tx, "00086"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("00086: commit: %w", err)
	}
	return nil
}

var timeSlotsAutoincrementUp = []string{
	`CREATE TABLE time_slots_new (
		id           INTEGER PRIMARY KEY AUTOINCREMENT,
		name_key     TEXT NOT NULL,
		icon         TEXT NOT NULL,
		sort_order   INTEGER NOT NULL DEFAULT 0,
		active       INTEGER NOT NULL DEFAULT 1,
		kind         TEXT NOT NULL DEFAULT 'meal' CHECK (kind IN ('light', 'meal')),
		band_min_pct REAL CHECK (band_min_pct IS NULL OR (band_min_pct >= 0 AND band_min_pct <= 100)),
		band_max_pct REAL CHECK (band_max_pct IS NULL OR (band_max_pct >= 0 AND band_max_pct <= 100))
	)`,
	`INSERT INTO time_slots_new (id, name_key, icon, sort_order, active, kind, band_min_pct, band_max_pct)
		SELECT id, name_key, icon, sort_order, active, kind, band_min_pct, band_max_pct FROM time_slots`,
	`DROP TABLE time_slots`,
	`ALTER TABLE time_slots_new RENAME TO time_slots`,
}

// downTimeSlotsAutoincrement keeps AUTOINCREMENT: it is harmless to the older
// schema, and rebuilding back would only reintroduce id reuse.
func downTimeSlotsAutoincrement(context.Context, *sql.DB) error {
	return nil
}
