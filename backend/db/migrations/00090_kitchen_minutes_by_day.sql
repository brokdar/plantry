-- +goose Up
-- The kitchen minutes of each day of the week (KIT-1c): a JSON list of seven
-- values, Monday first. The empty list, the default and what every existing
-- install keeps, means the weekday and weekend minutes count.
ALTER TABLE user_profile ADD COLUMN minutes_by_day TEXT NOT NULL DEFAULT '[]'
    CHECK (json_valid(minutes_by_day) AND json_array_length(minutes_by_day) IN (0, 7));

-- +goose Down
ALTER TABLE user_profile DROP COLUMN minutes_by_day;
