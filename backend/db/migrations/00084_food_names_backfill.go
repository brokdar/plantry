package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	"github.com/pressly/goose/v3"

	"github.com/jaltszeimer/plantry/backend/internal/domain/food"
)

func init() {
	goose.AddMigrationContext(upFoodNames, downFoodNames)
}

// upFoodNames gives the leaves the bundled synonym table knows by name
// (food.KnownNames) their German and English name, and displays the one in
// the profile's language. A leaf whose names another leaf has ("Onion" next
// to "Zwiebel") and one the table does not know keep only foods.name.
func upFoodNames(ctx context.Context, tx *sql.Tx) error {
	leaves, err := leafNamesByID(ctx, tx)
	if err != nil {
		return fmt.Errorf("00084: read leaves: %w", err)
	}
	for _, l := range leaves {
		names := food.KnownNames(l.name)
		if names == nil {
			continue
		}
		// One statement: a name that is taken stores neither.
		_, err := tx.ExecContext(ctx, `INSERT INTO food_names (food_id, lang, name)
			SELECT ?1, 'de', ?2 WHERE ?2 <> '' UNION ALL SELECT ?1, 'en', ?3 WHERE ?3 <> ''`,
			l.id, names[food.LangDE], names[food.LangEN])
		if err != nil && strings.Contains(err.Error(), "food name taken") {
			slog.InfoContext(ctx, "migration: food keeps its one name, another food has the translation", "food_id", l.id)
			continue
		}
		if err != nil {
			return fmt.Errorf("00084: names of food %d: %w", l.id, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE foods SET name = n.name FROM food_names n, user_profile p
		WHERE foods.kind = 'leaf' AND n.food_id = foods.id AND n.name <> foods.name
		  AND n.lang = CASE WHEN lower(p.locale) LIKE 'de%' THEN 'de' ELSE 'en' END`); err != nil {
		return fmt.Errorf("00084: displayed names: %w", err)
	}
	return nil
}

type leafRow struct {
	id   int64
	name string
}

func leafNamesByID(ctx context.Context, tx *sql.Tx) ([]leafRow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM foods WHERE kind = 'leaf' ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []leafRow
	for rows.Next() {
		var l leafRow
		if err := rows.Scan(&l.id, &l.name); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// downFoodNames drops the names; a displayed one stays as it is.
func downFoodNames(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM food_names`)
	return err
}
