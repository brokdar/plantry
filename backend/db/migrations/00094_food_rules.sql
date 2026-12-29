-- +goose Up
-- The household's standing food rules ("never fish on Fridays"), at most
-- foodrule.MaxRules, in the user's order. weekdays are mon..sun by comma, ''
-- for every day; without a slot the rule holds at every meal. food is a class
-- (meat, fish, vegetarian, vegan) or the words of a dish or an ingredient.
CREATE TABLE food_rules (
    id       INTEGER PRIMARY KEY,
    position INTEGER NOT NULL,
    weekdays TEXT NOT NULL DEFAULT '',
    slot_id  INTEGER REFERENCES time_slots(id) ON DELETE CASCADE,
    want     INTEGER NOT NULL CHECK (want IN (0, 1)),
    food     TEXT NOT NULL CHECK (food <> '')
);

-- +goose Down
DROP TABLE food_rules;
