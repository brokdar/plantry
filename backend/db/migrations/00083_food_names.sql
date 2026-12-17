-- +goose Up
-- The names of a leaf food: German, English, and the original name of the
-- database it came from ('source', e.g. "Onions, raw"). foods.name stays the
-- displayed one. A de or en name belongs to one leaf only, whatever the
-- language and the case (lower() folds ASCII only, hence the replaces); a
-- source name may be shared, as different foods can use one database entry.
CREATE TABLE food_names (
    food_id INTEGER NOT NULL REFERENCES foods(id) ON DELETE CASCADE,
    lang    TEXT NOT NULL CHECK (lang IN ('de', 'en', 'source')),
    name    TEXT NOT NULL CHECK (name <> ''),
    PRIMARY KEY (food_id, lang)
);
CREATE INDEX ix_food_names_fold ON food_names(lower(replace(replace(replace(replace(name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')));
CREATE INDEX ix_foods_leaf_name_fold ON foods(lower(replace(replace(replace(replace(name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é'))) WHERE kind = 'leaf';

-- +goose StatementBegin
CREATE TRIGGER food_names_unique_ai AFTER INSERT ON food_names
WHEN new.lang <> 'source' BEGIN
    SELECT RAISE(ABORT, 'food name taken')
    WHERE EXISTS (SELECT 1 FROM food_names n
                  WHERE n.lang <> 'source' AND n.food_id <> new.food_id AND lower(replace(replace(replace(replace(n.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')))
       OR EXISTS (SELECT 1 FROM foods f
                  WHERE f.kind = 'leaf' AND f.id <> new.food_id AND lower(replace(replace(replace(replace(f.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER food_names_unique_au AFTER UPDATE ON food_names
WHEN new.lang <> 'source' BEGIN
    SELECT RAISE(ABORT, 'food name taken')
    WHERE EXISTS (SELECT 1 FROM food_names n
                  WHERE n.lang <> 'source' AND n.food_id <> new.food_id AND lower(replace(replace(replace(replace(n.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')))
       OR EXISTS (SELECT 1 FROM foods f
                  WHERE f.kind = 'leaf' AND f.id <> new.food_id AND lower(replace(replace(replace(replace(f.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')));
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER foods_leaf_name_unique_ai AFTER INSERT ON foods
WHEN new.kind = 'leaf' BEGIN
    SELECT RAISE(ABORT, 'food name taken')
    WHERE EXISTS (SELECT 1 FROM food_names n
                  WHERE n.lang <> 'source' AND n.food_id <> new.id AND lower(replace(replace(replace(replace(n.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')))
       OR EXISTS (SELECT 1 FROM foods f
                  WHERE f.kind = 'leaf' AND f.id <> new.id AND lower(replace(replace(replace(replace(f.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')));
END;
-- +goose StatementEnd

-- Only a changed name is checked: older libraries may hold "onion" and "Onion".
-- +goose StatementBegin
CREATE TRIGGER foods_leaf_name_unique_au AFTER UPDATE OF name ON foods
WHEN new.kind = 'leaf' AND new.name <> old.name BEGIN
    SELECT RAISE(ABORT, 'food name taken')
    WHERE EXISTS (SELECT 1 FROM food_names n
                  WHERE n.lang <> 'source' AND n.food_id <> new.id AND lower(replace(replace(replace(replace(n.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')))
       OR EXISTS (SELECT 1 FROM foods f
                  WHERE f.kind = 'leaf' AND f.id <> new.id AND lower(replace(replace(replace(replace(f.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')) = lower(replace(replace(replace(replace(new.name, 'Ä', 'ä'), 'Ö', 'ö'), 'Ü', 'ü'), 'É', 'é')));
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER foods_leaf_name_unique_au;
DROP TRIGGER foods_leaf_name_unique_ai;
DROP INDEX ix_foods_leaf_name_fold;
DROP TABLE food_names;
